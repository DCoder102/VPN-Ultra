package model

// VPNAccess is a set of additional attachments on the primary client ID.
// Login is stable across renames. WorkerKey never leaves the server.
type VPNAccess struct {
	SoftUp, SoftDown, MieruUp, MieruDown, TrustUp, TrustDown int64  `gorm:"not null;default:0" json:"-"`
	TrustEpoch, BoxEpoch                                     string `gorm:"not null;default:''" json:"-"`
	VPNUp, VPNDown, BoxUp, BoxDown, MeterRevision            int64  `gorm:"not null;default:0" json:"-"`
	ClientID                                                 int    `gorm:"primaryKey;autoIncrement:false" json:"clientId"`
	Inbounds                                                 []int  `gorm:"serializer:json;type:text" json:"inbounds"`
	Login                                                    string `gorm:"uniqueIndex" json:"login"`
	Password                                                 string `json:"password"`
	WorkerKey                                                string `gorm:"uniqueIndex" json:"-"`
	Created                                                  int64  `json:"-"`
}

func (VPNAccess) TableName() string { return "vpn_access" }

// DeviceMeter is an accounting cursor, never a separate client account.
type DeviceMeter struct {
	ID                  string `gorm:"primaryKey" json:"id"`
	TokenHash           string `gorm:"uniqueIndex" json:"-"`
	ClientID            int    `gorm:"index" json:"clientId"`
	Created             int64
	Network, Device, IP string
	Seq, Up, Down, Seen int64
}
