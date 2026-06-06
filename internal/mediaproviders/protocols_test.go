package mediaproviders

import "testing"

func TestSupportsProtocolForMediaKinds(t *testing.T) {
	if !SupportsProtocol(KindImage, "openai_image") {
		t.Fatal("image should support openai_image")
	}
	if !SupportsProtocol(KindImage, "replicate") {
		t.Fatal("image should support replicate")
	}
	if SupportsProtocol(KindImage, "runway") {
		t.Fatal("image should not support runway")
	}
	if !SupportsProtocol(KindVideo, "runway") {
		t.Fatal("video should support runway")
	}
	if !SupportsProtocol(KindVideo, "replicate") {
		t.Fatal("video should support replicate")
	}
	if SupportsProtocol(KindVideo, "openai_image") {
		t.Fatal("video should not support openai_image")
	}
	if SupportsProtocol("audio", "replicate") {
		t.Fatal("unknown kind should not support protocols")
	}
}

func TestProtocolsForKindReturnsCopy(t *testing.T) {
	protocols := ProtocolsForKind(KindImage)
	if len(protocols) == 0 {
		t.Fatal("expected image protocols")
	}
	protocols[0] = "mutated"
	if SupportsProtocol(KindImage, "mutated") {
		t.Fatal("returned protocol list should be defensive copy")
	}
}

func TestErrorString(t *testing.T) {
	err := Error{Code: ErrUnsupportedKind, Message: "video is not supported"}
	if got, want := err.Error(), "unsupported_kind: video is not supported"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	withoutMessage := Error{Code: ErrStoreFailed}
	if got, want := withoutMessage.Error(), "store_failed"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
