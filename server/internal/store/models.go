package store

type Admin struct {
	ID                 string
	Username           string
	PasswordHash       string
	OIDCSub            *string
	MustChangePassword bool
	Status             string
	CreatedAt          int64
	LastLoginAt        *int64
}

type AdminSession struct {
	ID        string
	AdminID   string
	TokenHash string
	CSRFToken string
	ExpiresAt int64
	CreatedAt int64
	RevokedAt *int64
}

type User struct {
	ID          string
	OIDCSub     string
	Username    string
	Email       string
	Status      string
	CreatedAt   int64
	LastLoginAt *int64
}

type UserSession struct {
	ID        string
	UserID    string
	DeviceID  *string
	TokenHash string
	ExpiresAt int64
	CreatedAt int64
	RevokedAt *int64
}

type Network struct {
	ID          string
	DisplayName string
	NetworkName string
	PeerURLs    string // JSON array
	AdminSSH    string
	AdminCLI    string
	GroupName   string
	CIDR        string
	PoolStart   string
	PoolEnd     string
	ReadyAddr   string
	Enabled     bool
	CreatedAt   int64
	UpdatedAt   int64
}

type Device struct {
	ID                  string
	UserID              string
	PublicKey           string
	Platform            string
	Name                string
	Status              string
	NetworkID           *string
	IPv4                *string
	CredentialID        *string
	CredentialExpiresAt *int64
	LastSeenAt          *int64
	CreatedAt           int64
	UpdatedAt           int64
}

type Credential struct {
	ID        string
	NetworkID string
	DeviceID  string
	Status    string
	ExpiresAt int64
	CreatedAt int64
	RevokedAt *int64
}

type Audit struct {
	ID         int64
	CreatedAt  int64
	ActorType  string
	ActorID    string
	Action     string
	TargetType string
	TargetID   string
	NetworkID  *string
	Result     string
	DetailJSON string
	RequestID  string
}
