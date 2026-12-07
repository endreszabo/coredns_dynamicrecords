module github.com/endreszabo/coredns_dynamicrecords/client

go 1.21

require (
	github.com/endreszabo/coredns_dynamicrecords v0.0.0
	github.com/farsightsec/golang-framestream v0.3.0
	github.com/miekg/dns v1.1.58
)

require (
	golang.org/x/mod v0.14.0 // indirect
	golang.org/x/net v0.20.0 // indirect
	golang.org/x/sys v0.16.0 // indirect
	golang.org/x/tools v0.17.0 // indirect
)

replace github.com/endreszabo/coredns_dynamicrecords => ../
