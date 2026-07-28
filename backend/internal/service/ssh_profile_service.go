package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
	"go-ip-calculator/backend/internal/repository"
)

type SaveSSHProfileRequest struct {
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	AuthMode   string `json:"authMode"` // "password" | "key"
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"privateKey,omitempty"`
}

// SSHProfileSummary is everything about a saved profile EXCEPT its secret —
// this is the only shape ever returned by the API; the password/private key
// is decrypted server-side only when a profile is actually used to connect.
type SSHProfileSummary struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	Username  string    `json:"username"`
	AuthMode  string    `json:"authMode"`
	CreatedAt time.Time `json:"createdAt"`
}

type SSHProfileService struct {
	repo repository.SSHProfileRepository
	key  []byte
}

// NewSSHProfileService loads (or creates, on first run) the AES-256 key
// used to encrypt every saved profile's secret — see ssh_profile_crypto.go.
func NewSSHProfileService(repo repository.SSHProfileRepository, dbDSN string) (*SSHProfileService, error) {
	key, err := loadOrCreateSSHProfileKey(dbDSN)
	if err != nil {
		return nil, err
	}
	return &SSHProfileService{repo: repo, key: key}, nil
}

func (s *SSHProfileService) Save(ctx context.Context, req SaveSSHProfileRequest) (SSHProfileSummary, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return SSHProfileSummary{}, subnet.CodeError{Code: "INVALID_SSH_PROFILE", Err: errors.New("a profile name is required")}
	}

	host, err := validateHost(req.Host)
	if err != nil {
		return SSHProfileSummary{}, err
	}

	username := strings.TrimSpace(req.Username)
	if username == "" {
		return SSHProfileSummary{}, subnet.CodeError{Code: "INVALID_SSH_PROFILE", Err: errors.New("a username is required")}
	}

	port := req.Port
	if port == 0 {
		port = 22
	}

	var secret string
	switch req.AuthMode {
	case "password":
		secret = req.Password
	case "key":
		secret = req.PrivateKey
	default:
		return SSHProfileSummary{}, subnet.CodeError{Code: "INVALID_SSH_PROFILE", Err: errors.New("authMode must be \"password\" or \"key\"")}
	}
	if secret == "" {
		return SSHProfileSummary{}, subnet.CodeError{Code: "INVALID_SSH_PROFILE", Err: errors.New("a password or private key is required")}
	}

	encrypted, err := encryptSecret(s.key, secret)
	if err != nil {
		return SSHProfileSummary{}, err
	}

	profile := &repository.SSHProfile{
		ID:              newID("sshprof"),
		Name:            name,
		Host:            host,
		Port:            port,
		Username:        username,
		AuthMode:        req.AuthMode,
		EncryptedSecret: encrypted,
	}
	if err := s.repo.Create(ctx, profile); err != nil {
		return SSHProfileSummary{}, err
	}
	return summaryFromSSHProfile(*profile), nil
}

func (s *SSHProfileService) List(ctx context.Context) ([]SSHProfileSummary, error) {
	items, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	summaries := make([]SSHProfileSummary, 0, len(items))
	for _, item := range items {
		summaries = append(summaries, summaryFromSSHProfile(item))
	}
	return summaries, nil
}

func (s *SSHProfileService) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}

// resolveSecret loads a saved profile and decrypts its stored secret. This
// is intentionally unexported — it's only ever called from within this
// package (TestSSHConnection / CreateJob resolving a sshProfileId), never
// exposed as a "get the secret back" API endpoint.
func (s *SSHProfileService) resolveSecret(ctx context.Context, id string) (host string, port int, username string, authMode string, secret string, err error) {
	profile, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return "", 0, "", "", "", err
	}
	secret, err = decryptSecret(s.key, profile.EncryptedSecret)
	if err != nil {
		return "", 0, "", "", "", err
	}
	return profile.Host, profile.Port, profile.Username, profile.AuthMode, secret, nil
}

func summaryFromSSHProfile(p repository.SSHProfile) SSHProfileSummary {
	return SSHProfileSummary{
		ID:        p.ID,
		Name:      p.Name,
		Host:      p.Host,
		Port:      p.Port,
		Username:  p.Username,
		AuthMode:  p.AuthMode,
		CreatedAt: p.CreatedAt,
	}
}
