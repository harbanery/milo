package quickchat

type CreateQuickChatRequest struct {
	Label     string `json:"label" validate:"required"`
	Prompt    string `json:"prompt" validate:"required"`
	Shortcut  string `json:"shortcut"`
	Answer    string `json:"answer"`
	SortOrder int    `json:"sort_order"`
	Status    string `json:"status"`
}

type UpdateQuickChatRequest struct {
	Label     *string `json:"label"`
	Prompt    *string `json:"prompt"`
	Shortcut  *string `json:"shortcut"`
	Answer    *string `json:"answer"`
	SortOrder *int    `json:"sort_order"`
	Status    *string `json:"status"`
}
