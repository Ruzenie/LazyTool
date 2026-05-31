package discussion

type Participant struct {
	ID               string `json:"id,omitempty"`
	Name             string `json:"name"`
	Role             string `json:"role"`
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	System           string `json:"system"`
	AvatarSymbol     string `json:"avatar_symbol,omitempty"`
	AvatarAccent     string `json:"avatar_accent,omitempty"`
	AvatarBackground string `json:"avatar_background,omitempty"`
	AvatarImage      string `json:"avatar_image,omitempty"`
}

type RoundMessage struct {
	Participant string `json:"participant"`
	Content     string `json:"content"`
	Round       int    `json:"round"`
}
