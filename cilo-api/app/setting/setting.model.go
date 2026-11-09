package setting

type SettingItem struct {
	Key   string `json:"key" validate:"required"`
	Value any    `json:"value"`
}

type UpdateSettingsRequest struct {
	Settings []SettingItem `json:"settings" validate:"required,min=1,dive"`
}

type PortalConfigResponse struct {
	AppName        string `json:"app_name"`
	AppDescription string `json:"app_description"`
}
