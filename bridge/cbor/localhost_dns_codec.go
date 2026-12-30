// SPDX-License-Identifier: BSD-3-Clause
// Pure wrapper around pinned x/net/dns/dnsmessage, no DNS resolution or network I/O.
package main

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"golang.org/x/net/dns/dnsmessage"
)

func localhostDNSQuestion(raw string) (dnsmessage.Header, dnsmessage.Question, error) {
	b, e := hex.DecodeString(raw)
	if e != nil {
		return dnsmessage.Header{}, dnsmessage.Question{}, e
	}
	var p dnsmessage.Parser
	h, e := p.Start(b)
	if e != nil {
		return h, dnsmessage.Question{}, e
	}
	q, e := p.Question()
	return h, q, e
}
func localhostDNSCodec(op, raw, mode string) map[string]any {
	h, q, e := localhostDNSQuestion(raw)
	if e != nil {
		return map[string]any{"error": e.Error()}
	}
	if op == "dns_query" {
		return map[string]any{"name": q.Name.String(), "type": uint16(q.Type), "class": uint16(q.Class), "id": h.ID}
	}
	header := dnsmessage.Header{ID: h.ID, Response: true, Authoritative: true}
	if mode == "nxdomain" {
		header.RCode = dnsmessage.RCodeNameError
	}
	b := dnsmessage.NewBuilder(make([]byte, 2, 128), header)
	b.EnableCompression()
	if e = b.StartQuestions(); e != nil {
		return map[string]any{"error": e.Error()}
	}
	if e = b.Question(q); e != nil {
		return map[string]any{"error": e.Error()}
	}
	if mode != "nxdomain" {
		if e = b.StartAnswers(); e != nil {
			return map[string]any{"error": e.Error()}
		}
		rh := dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 600}
		switch mode {
		case "A":
			e = b.AResource(rh, dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}})
		case "AAAA":
			var loop [16]byte
			loop[15] = 1
			e = b.AAAAResource(rh, dnsmessage.AAAAResource{AAAA: loop})
		case "empty":
		default:
			e = fmt.Errorf("invalid DNS response mode")
		}
		if e != nil {
			return map[string]any{"error": e.Error()}
		}
	}
	msg, e := b.Finish()
	if e != nil {
		return map[string]any{"error": e.Error()}
	}
	binary.BigEndian.PutUint16(msg, uint16(len(msg)-2))
	return map[string]any{"hex": hex.EncodeToString(msg), "error": ""}
}
