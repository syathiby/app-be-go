package fcm

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type serviceAccount struct {
	path        string
	projectID   string
	clientEmail string
	privateKey  *rsa.PrivateKey
	tokenURI    string
}

type tokenCache struct {
	token   string
	expired time.Time
}

type Pengirim struct {
	mu    sync.Mutex
	akun  []serviceAccount
	token map[string]tokenCache
	klien *http.Client
}

func New() *Pengirim {
	return &Pengirim{
		token: map[string]tokenCache{},
		klien: &http.Client{Timeout: 8 * time.Second},
	}
}

func (p *Pengirim) MuatDaftarAkun(raw string) {
	daftar := []string{}
	for _, bagian := range strings.Split(raw, ",") {
		if potong := strings.TrimSpace(bagian); potong != "" {
			daftar = append(daftar, potong)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.akun = p.akun[:0]
	for _, path := range daftar {
		akun, err := muatServiceAccount(path)
		if err != nil {
			continue
		}
		p.akun = append(p.akun, akun)
	}
}

func muatServiceAccount(path string) (serviceAccount, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return serviceAccount{}, err
	}
	var isi struct {
		ProjectID   string `json:"project_id"`
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal(data, &isi); err != nil {
		return serviceAccount{}, err
	}
	if isi.ProjectID == "" || isi.ClientEmail == "" || isi.PrivateKey == "" {
		return serviceAccount{}, fmt.Errorf("service account tidak lengkap")
	}
	blok, _ := pem.Decode([]byte(isi.PrivateKey))
	if blok == nil {
		return serviceAccount{}, fmt.Errorf("private key bukan PEM")
	}
	kunci, err := x509.ParsePKCS8PrivateKey(blok.Bytes)
	if err != nil {
		kunciRSA, err2 := x509.ParsePKCS1PrivateKey(blok.Bytes)
		if err2 != nil {
			return serviceAccount{}, err
		}
		kunci = kunciRSA
	}
	rsaKey, ok := kunci.(*rsa.PrivateKey)
	if !ok {
		return serviceAccount{}, fmt.Errorf("private key bukan RSA")
	}
	tokenURI := isi.TokenURI
	if tokenURI == "" {
		tokenURI = "https://oauth2.googleapis.com/token"
	}
	return serviceAccount{
		path:        path,
		projectID:   isi.ProjectID,
		clientEmail: isi.ClientEmail,
		privateKey:  rsaKey,
		tokenURI:    tokenURI,
	}, nil
}

func (p *Pengirim) accessToken(ctx context.Context, akun serviceAccount) (string, error) {
	p.mu.Lock()
	cache, ada := p.token[akun.path]
	p.mu.Unlock()
	if ada && cache.expired.After(time.Now().Add(60*time.Second)) {
		return cache.token, nil
	}

	now := time.Now()
	header := map[string]any{"alg": "RS256", "typ": "JWT"}
	claim := map[string]any{
		"iss":   akun.clientEmail,
		"scope": "https://www.googleapis.com/auth/firebase.messaging",
		"aud":   akun.tokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	claimJSON, err := json.Marshal(claim)
	if err != nil {
		return "", err
	}
	beban := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(claimJSON)
	harga := sha256.Sum256([]byte(beban))
	tanda, err := rsa.SignPKCS1v15(rand.Reader, akun.privateKey, crypto.SHA256, harga[:])
	if err != nil {
		return "", err
	}
	assertion := beban + "." + base64.RawURLEncoding.EncodeToString(tanda)

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, akun.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := p.klien.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token FCM ditolak: http %d", res.StatusCode)
	}
	var balasan struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &balasan); err != nil {
		return "", err
	}
	if balasan.AccessToken == "" {
		return "", fmt.Errorf("token FCM kosong")
	}
	masa := time.Duration(balasan.ExpiresIn) * time.Second
	if masa <= 0 {
		masa = time.Hour
	}
	p.mu.Lock()
	p.token[akun.path] = tokenCache{token: balasan.AccessToken, expired: now.Add(masa)}
	p.mu.Unlock()
	return balasan.AccessToken, nil
}

func (p *Pengirim) Kirim(ctx context.Context, tokenDevice, title, body, clickAction string) bool {
	tokenDevice = strings.TrimSpace(tokenDevice)
	if tokenDevice == "" || tokenDevice == "null" || len(tokenDevice) < 50 {
		return false
	}
	if clickAction == "" {
		clickAction = "FLUTTER_NOTIFICATION_CLICK"
	}

	p.mu.Lock()
	akun := append([]serviceAccount(nil), p.akun...)
	p.mu.Unlock()

	for _, sa := range akun {
		accessToken, err := p.accessToken(ctx, sa)
		if err != nil {
			log.Printf("fcm: token akses gagal: %v", err)
			continue
		}
		pesan := map[string]any{
			"message": map[string]any{
				"token": tokenDevice,
				"notification": map[string]any{
					"title": title,
					"body":  body,
				},
				"android": map[string]any{
					"priority": "high",
					"notification": map[string]any{
						"click_action": clickAction,
					},
				},
				"apns": map[string]any{
					"headers": map[string]any{"apns-priority": "10"},
				},
				"data": map[string]any{
					"source": clickAction,
				},
			},
		}
		bodyJSON, err := json.Marshal(pesan)
		if err != nil {
			continue
		}
		url := "https://fcm.googleapis.com/v1/projects/" + url.PathEscape(sa.projectID) + "/messages:send"
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(string(bodyJSON)))
		if err != nil {
			continue
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		req.Header.Set("Content-Type", "application/json; UTF-8")

		res, err := p.klien.Do(req)
		if err != nil {
			log.Printf("fcm: gagal menghubungi server: %v", err)
			continue
		}
		isi, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if res.StatusCode == http.StatusOK {
			return true
		}
		log.Printf("fcm: ditolak server, http %d: %s", res.StatusCode, potong(isi, 200))
	}
	return false
}

func potong(v []byte, panjang int) string {
	if len(v) > panjang {
		return string(v[:panjang])
	}
	return string(v)
}
