package agentcatalog

import "testing"

func TestStoreCreateCustomAppliesDefaults(t *testing.T) {
	store := NewStore(t.TempDir())

	item, err := store.CreateCustom(CustomAgentRequest{
		Name:           "Release coordinator",
		Role:           "Coordinate releases",
		SystemPrompt:   "Coordinate the release.",
		OutputContract: "Return a release checklist.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.ID == "" || item.Source != "custom" || !item.Editable || !item.Enabled {
		t.Fatalf("item = %#v", item)
	}
	if item.Category != "custom" {
		t.Fatalf("Category = %q", item.Category)
	}
	if len(item.AvailableIn) != 1 || item.AvailableIn[0] != "discussion" {
		t.Fatalf("AvailableIn = %#v", item.AvailableIn)
	}
}

func TestStoreCreateCustomRejectsUnsupportedAvatarImage(t *testing.T) {
	store := NewStore(t.TempDir())

	_, err := store.CreateCustom(CustomAgentRequest{
		Name:           "Release coordinator",
		Role:           "Coordinate releases",
		SystemPrompt:   "Coordinate the release.",
		OutputContract: "Return a release checklist.",
		AvatarImage:    "https://example.com/avatar.png",
	})
	if err == nil || err.Error() != "avatar_image must be a png or jpeg data URL" {
		t.Fatalf("err = %v", err)
	}
}
