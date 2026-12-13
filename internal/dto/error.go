package dto

type Problem struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

type Error struct {
	Error Problem `json:"error"`
}
