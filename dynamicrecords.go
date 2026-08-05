package dynamicrecords

import (
	"context"
	"strings"

	"github.com/coredns/coredns/plugin"
	"github.com/coredns/coredns/plugin/metrics"
	"github.com/coredns/coredns/plugin/pkg/log"
	"github.com/coredns/coredns/plugin/pkg/nonwriter"
	"github.com/coredns/coredns/request"
	"github.com/miekg/dns"
)

// DynamicRecords is a CoreDNS plugin that serves records from an in-memory buffer
type DynamicRecords struct {
	Next         plugin.Handler
	sharedServer *SharedServer
}

// Name returns the plugin name
func (dr *DynamicRecords) Name() string {
	return pluginName
}

type EnhancedRequest struct {
	request.Request
	res *dns.Msg
}

// ServeDNS implements the plugin.Handler interface
func (dr *DynamicRecords) ServeDNS(ctx context.Context, w dns.ResponseWriter, r *dns.Msg) (int, error) {
	nw := nonwriter.New(w)

	log.Infof("calling next plugin: %v with question: %#v", dr.Next, r.Question[0]) //: %v\n", r)
	// Call downstream plugins
	rcode, err := plugin.NextOrFailure(dr.Name(), dr.Next, ctx, nw, r)
	if err != nil {
		log.Errorf("downstream returned error: %v", err)
		errorCount.WithLabelValues(metrics.WithServer(ctx)).Inc()
		return rcode, err
	}
	if nw.Msg == nil {
		log.Errorf("downstream returned empty answer")
		errorCount.WithLabelValues(metrics.WithServer(ctx)).Inc()
		return rcode, err
	}

	req := EnhancedRequest{Request: request.Request{W: w, Req: r}}

	//coredns caches QName()
	qname := req.QName()

	//but not Name() so we have to lowercase it ourselves for efficient lookups
	normalizedQname := strings.ToLower(qname)

	// Try to get records from shared buffer
	records := dr.sharedServer.store.Get(normalizedQname, req.QType())
	if len(records) == 0 {
		bufferLookupCount.WithLabelValues("miss").Inc()
		w.WriteMsg(nw.Msg)
		return rcode, err
	}

	bufferLookupCount.WithLabelValues("hit").Inc()

	req.res = nw.Msg
	if req.res == nil {
		log.Debugf("downstream did not write a Msg")
		req.res = new(dns.Msg)
		req.res.SetReply(r)
		req.res.Authoritative = true
	} else {
		log.Debugf("downstream returned Msg: %s", req.res)
	}

	// We have records to append, set rcode to success
	req.res.Rcode = dns.RcodeSuccess
	req.res.Answer = append(req.res.Answer, records...)

	// Write the modified response
	w.WriteMsg(req.res)
	return dns.RcodeSuccess, err

}
