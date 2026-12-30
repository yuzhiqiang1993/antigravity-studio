package passwordbook

import (
	"errors"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp/totp"
	"github.com/yuzhiqiang1993/antigravity-studio/pkg/model"
)

var (
	ErrEmail    = errors.New("invalid or duplicate email")
	ErrPassword = errors.New("empty password book entry")
	ErrProfile  = errors.New("profile already linked")
	ErrSeed     = errors.New("invalid TOTP secret")
)

// Entry 仅用于已解锁的密码本。密码和设置密钥只按单条读取。
type Entry struct {
	ID, Email, AccountID       string
	Phone, RecoveryEmail, Note string
	Status                     string `json:",omitempty"`
	CoolingStart               int64  `json:",omitempty"`
	CoolingDays                int    `json:",omitempty"`
	Profile                    model.BrowserLaunchTarget
	HasTOTP                    bool
	HasPassword                bool `json:"-"`
	HasProxyCandidates         bool `json:"-"`
}

type record struct {
	Entry
	Password, Seed []byte
	Candidates     []model.BrowserCustomProxy `json:",omitempty"`
}

func wipe(rows []record) {
	for i := range rows {
		clear(rows[i].Password)
		clear(rows[i].Seed)
	}
}

func (b *Book) List() ([]Entry, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.records()
	if err != nil {
		return nil, err
	}
	defer wipe(rows)
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = r.Entry
		out[i].HasPassword = len(r.Password) > 0
		out[i].HasProxyCandidates = len(r.Candidates) > 0
	}
	return out, nil
}

func find(rows []record, id string) int {
	return slices.IndexFunc(rows, func(r record) bool { return r.ID == id })
}

// Save 空 ID 新建，编辑时密码和种子留空即保留原值。
func (b *Book) Save(e Entry, password, seed string, removeSeed bool) (Entry, error) {
	return b.SaveEntry(e, password, seed, false, removeSeed)
}

// SaveEntry 保存条目并显式区分保留原值与清除密码或 2FA 密钥。
func (b *Book) SaveEntry(e Entry, password, seed string, removePassword, removeSeed bool) (Entry, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.records()
	if err != nil {
		return Entry{}, err
	}
	defer wipe(rows)
	e.Email = strings.TrimSpace(e.Email)
	e.Phone = strings.TrimSpace(e.Phone)
	e.RecoveryEmail = strings.TrimSpace(e.RecoveryEmail)
	e.Note = strings.TrimSpace(e.Note)
	e.Status = strings.TrimSpace(e.Status)
	if !e.validCooling() {
		return Entry{}, ErrCooling
	}
	if e.RecoveryEmail != "" {
		if a, err := mail.ParseAddress(e.RecoveryEmail); err != nil || a.Address != e.RecoveryEmail {
			return Entry{}, ErrRecovery
		}
	}
	_, domain, _ := strings.Cut(e.Email, "@")
	if addr, err := mail.ParseAddress(e.Email); err != nil || addr.Address != e.Email || !strings.Contains(domain, ".") {
		return Entry{}, ErrEmail
	}
	for _, r := range rows {
		if r.ID == e.ID {
			continue
		}
		if strings.EqualFold(r.Email, e.Email) || e.AccountID != "" && r.AccountID == e.AccountID {
			return Entry{}, ErrEmail
		}
		if e.Profile.Mode != "" && e.Profile == r.Profile {
			return Entry{}, ErrProfile
		}
	}
	i := find(rows, e.ID)
	if e.ID == "" {
		e.ID = uuid.NewString()
		i = len(rows)
		rows = append(rows, record{})
	} else if i < 0 {
		return Entry{}, ErrStorage
	}
	r := &rows[i]
	if removePassword || password != "" {
		clear(r.Password)
		r.Password = nil
		if !removePassword {
			r.Password = []byte(password)
			defer clear(r.Password)
		}
	}
	if removeSeed || seed != "" {
		clear(r.Seed)
		r.Seed = nil
		if !removeSeed {
			r.Seed, err = parseSeed(seed)
			if err != nil {
				return Entry{}, err
			}
			defer clear(r.Seed)
		}
	}
	e.HasPassword, e.HasTOTP = len(r.Password) > 0, len(r.Seed) > 0
	e.HasProxyCandidates = len(r.Candidates) > 0
	if e.Empty() {
		return Entry{}, ErrPassword
	}
	r.Entry = e
	if err := b.write(rows, b.data[:headerSize]); err != nil {
		return Entry{}, err
	}
	return e, nil
}

func (b *Book) Delete(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.records()
	if err != nil {
		return err
	}
	defer wipe(rows)
	i := find(rows, id)
	if i < 0 {
		return ErrStorage
	}
	wipe(rows[i : i+1])
	return b.write(slices.Delete(rows, i, i+1), b.data[:headerSize])
}

func (b *Book) Password(id string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.records()
	if err != nil {
		return "", err
	}
	defer wipe(rows)
	i := find(rows, id)
	if i < 0 {
		return "", ErrStorage
	}
	if len(rows[i].Password) == 0 {
		return "", ErrPassword
	}
	return string(rows[i].Password), nil
}

func (b *Book) Code(id string, now time.Time) (string, int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.records()
	if err != nil {
		return "", 0, err
	}
	defer wipe(rows)
	i := find(rows, id)
	if i < 0 || len(rows[i].Seed) == 0 || now.Unix() < 0 {
		return "", 0, ErrSeed
	}
	code, err := totp.GenerateCode(string(rows[i].Seed), now)
	if err != nil {
		return "", 0, ErrSeed
	}
	return code, 30 - int(now.Unix()%30), nil
}

// SetupKey 仅供原生编辑页确认后迁移验证器，不从列表或动态码操作返回。
func (b *Book) SetupKey(id string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.records()
	if err != nil {
		return "", err
	}
	defer wipe(rows)
	i := find(rows, id)
	if i < 0 || len(rows[i].Seed) == 0 {
		return "", ErrSeed
	}
	return string(rows[i].Seed), nil
}
