package quickchat

type CreateQuickChatRequest struct {
	Label     string `json:"label" validate:"required"`
	Prompt    string `json:"prompt" validate:"required"`
	SortOrder int    `json:"sort_order"`
	Status    string `json:"status"`
}

type UpdateQuickChatRequest struct {
	Label     *string `json:"label"`
	Prompt    *string `json:"prompt"`
	SortOrder *int    `json:"sort_order"`
	Status    *string `json:"status"`
}
