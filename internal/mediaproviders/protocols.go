package mediaproviders

var protocolsByKind = map[Kind][]string{
	KindImage: {"openai_images", "gemini_image", "stability_image", "replicate_predictions", "fal_queue", "custom_http_json"},
	KindVideo: {"gemini_video", "replicate_predictions", "fal_queue", "runway_video", "custom_http_json"},
}

func SupportsProtocol(kind Kind, protocol string) bool {
	for _, candidate := range protocolsByKind[kind] {
		if candidate == protocol {
			return true
		}
	}
	return false
}

func ProtocolsForKind(kind Kind) []string {
	protocols := protocolsByKind[kind]
	return append([]string(nil), protocols...)
}
