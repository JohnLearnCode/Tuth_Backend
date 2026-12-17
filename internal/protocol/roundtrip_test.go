package protocol_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	tuthv1 "github.com/tuth/backend/internal/protocol/tuth/v1"
)

func TestEnvelopeRoundTrip(t *testing.T) {
	in := &tuthv1.Envelope{
		ProtocolVersion: 1,
		Type:            tuthv1.MessageType_MESSAGE_TYPE_OFFER,
		RequestId:       "req-1",
		SessionId:       "session-1",
		FromDeviceId:    "device-a",
		ToDeviceId:      "device-b",
		SentAtUnixMs:    123456789,
		Payload: &tuthv1.Envelope_Offer{
			Offer: &tuthv1.Offer{
				Sdp:             "v=0\r\n",
				DtlsFingerprint: "sha-256 AA:BB:CC",
				RelayPreferred:  true,
			},
		},
	}

	raw, err := proto.Marshal(in)
	if err != nil {
		t.Fatalf("proto.Marshal() error = %v", err)
	}

	out := &tuthv1.Envelope{}
	if err := proto.Unmarshal(raw, out); err != nil {
		t.Fatalf("proto.Unmarshal() error = %v", err)
	}

	if !proto.Equal(in, out) {
		t.Fatalf("round-trip mismatch:\n in = %v\nout = %v", in, out)
	}
	if out.GetType() != tuthv1.MessageType_MESSAGE_TYPE_OFFER {
		t.Fatalf("type = %v, want OFFER", out.GetType())
	}
	if out.GetOffer().GetSdp() != "v=0\r\n" {
		t.Fatalf("offer.sdp = %q", out.GetOffer().GetSdp())
	}
}

func TestEnvelopeOneofPayloads(t *testing.T) {
	envelopes := []*tuthv1.Envelope{
		{Payload: &tuthv1.Envelope_Heartbeat{Heartbeat: &tuthv1.Heartbeat{Sequence: 7}}},
		{Payload: &tuthv1.Envelope_IceCandidate{IceCandidate: &tuthv1.IceCandidate{Candidate: "candidate:1", SdpMid: "0", SdpMlineIndex: 0}}},
		{Payload: &tuthv1.Envelope_IceFailed{IceFailed: &tuthv1.IceFailed{Reason: "timeout"}}},
		{Payload: &tuthv1.Envelope_Error{Error: &tuthv1.ProtocolError{Code: "rate_limited", Message: "slow down", Retryable: true}}},
	}

	for i, in := range envelopes {
		raw, err := proto.Marshal(in)
		if err != nil {
			t.Fatalf("case %d: marshal error = %v", i, err)
		}
		out := &tuthv1.Envelope{}
		if err := proto.Unmarshal(raw, out); err != nil {
			t.Fatalf("case %d: unmarshal error = %v", i, err)
		}
		if !proto.Equal(in, out) {
			t.Fatalf("case %d: round-trip mismatch", i)
		}
	}
}
