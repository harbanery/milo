package setting

type UpdateSettingsRequest struct {
	Threshold      *int `json:"threshold"`
	TimeoutSeconds *int `json:"timeout_seconds"`
	PageSize       *int `json:"page_size"`
}

type SystemSettingsData struct {
	Threshold      int `json:"threshold"`
	TimeoutSeconds int `json:"timeout_seconds"`
	PageSize       int `json:"page_size"`
}

type PortalConfigResponse struct {
	AppName        string `json:"app_name"`
	AppDescription string `json:"app_description"`
}
