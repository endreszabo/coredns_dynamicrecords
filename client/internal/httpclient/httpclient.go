// Package httpclient provides single-server HTTPS helpers for the dynamicrecords API.
package httpclient

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/endreszabo/coredns_dynamicrecords/protocol"
)

// addRequest mirrors the JSON body accepted by POST /records.
type addRequest struct {
	Records []string `json:"records"`
	Expiry  int64    `json:"expiry"`
	Replace bool     `json:"replace"`
}

// deleteRequest mirrors the JSON body accepted by POST /records/delete.
type deleteRequest struct {
	Records []string `json:"records"`
}

func newClient(tlsCfg *tls.Config) *http.Client {
	cfg := tlsCfg.Clone()
	if len(cfg.NextProtos) == 0 {
		cfg.NextProtos = []string{"h2", "http/1.1"}
	}
	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: cfg,
			ForceAttemptHTTP2: true,
		},
	}
}

func doJSON(client *http.Client, method, url string, body any) (protocol.APIResponse, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return protocol.APIResponse{}, fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return protocol.APIResponse{}, fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := client.Do(req)
	if err != nil {
		return protocol.APIResponse{}, err
	}
	defer resp.Body.Close()

	var apiResp protocol.APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return protocol.APIResponse{}, fmt.Errorf("decode response (HTTP %d): %w", resp.StatusCode, err)
	}
	return apiResp, nil
}

// AddRecords POSTs an add-records request to https://addr/records.
func AddRecords(addr string, tlsCfg *tls.Config, records []string, expiry int64, replace bool) (protocol.APIResponse, error) {
	return doJSON(newClient(tlsCfg), http.MethodPost, "https://"+addr+"/records",
		addRequest{Records: records, Expiry: expiry, Replace: replace})
}

// DeleteRecords POSTs a delete request to https://addr/records/delete.
func DeleteRecords(addr string, tlsCfg *tls.Config, records []string) (protocol.APIResponse, error) {
	return doJSON(newClient(tlsCfg), http.MethodPost, "https://"+addr+"/records/delete",
		deleteRequest{Records: records})
}

// Health fetches https://addr/health and returns the raw response body.
func Health(addr string, tlsCfg *tls.Config) (string, error) {
	client := newClient(tlsCfg)
	resp, err := client.Get("https://" + addr + "/health")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	// Pretty-print the JSON.
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return string(raw), nil
	}
	return buf.String(), nil
}
