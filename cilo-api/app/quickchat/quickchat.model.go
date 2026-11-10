package quickchat

type CreateQuickChatRequest struct {
	CategoryID string `json:"category_id"`
	Shortcut   string `json:"shortcut"`
	Title      string `json:"title" validate:"required"`
	Message    string `json:"message" validate:"required"`
	Status     string `json:"status"`
}

type UpdateQuickChatRequest struct {
	CategoryID *string `json:"category_id"`
	Shortcut   *string `json:"shortcut"`
	Title      *string `json:"title"`
	Message    *string `json:"message"`
	Status     *string `json:"status"`
}

type CreateQuickChatCategoryRequest struct {
	Name      string `json:"name" validate:"required"`
	SortOrder int    `json:"sort_order"`
}

type UpdateQuickChatCategoryRequest struct {
	Name      *string `json:"name"`
	SortOrder *int    `json:"sort_order"`
}
