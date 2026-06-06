package mediaproviders

var protocolsByKind = map[Kind][]string{
	KindImage: {"openai_image", "replicate"},
	KindVideo: {"openai_video", "runway", "replicate"},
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
