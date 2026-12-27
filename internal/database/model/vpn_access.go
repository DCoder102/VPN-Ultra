package model

// VPNAccess is a set of additional attachments on the primary client ID.
// Login is stable across renames. WorkerKey never leaves the server.
type VPNAccess struct {
	ClientID  int    `gorm:"primaryKey;autoIncrement:false" json:"clientId"`
	Inbounds  []int  `gorm:"serializer:json;type:text" json:"inbounds"`
	Login     string `gorm:"uniqueIndex" json:"login"`
	Password  string `json:"password"`
	WorkerKey string `gorm:"uniqueIndex" json:"-"`
	Created   int64  `json:"-"`
}

func (VPNAccess) TableName() string { return "vpn_access" }
