// Package server fala com a API do NextRefuel. Tempo limite curto, sem repetição: o
// próximo evento da CLI tenta de novo.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// Default é o servidor de produção. NEXTREFUEL_SERVER troca (testes, servidor local).
// Até o domínio nextrefuel.dev existir, é o endereço do Worker; depois, api.nextrefuel.dev
// aponta para o mesmo Worker (ADR 0001) e esta linha muda.
const Default = "https://token-widget-server.henrique-messiasit.workers.dev"

// ErrUnauthorized: o servidor não reconhece mais o token (computador desconectado no app
// ou conta excluída). O núcleo apaga a conexão local.
var ErrUnauthorized = errors.New("não autorizado")

type Client struct {
	Base      string
	Token     string
	UserAgent string
	HTTP      *http.Client
}

// URL escolhe o servidor: a variável, o gravado na conexão, ou o padrão.
func URL(saved string) string {
	if v := strings.TrimRight(os.Getenv("NEXTREFUEL_SERVER"), "/"); v != "" {
		return v
	}
	if saved != "" {
		return saved
	}
	return Default
}

func New(base, token, version string) *Client {
	return &Client{Base: base, Token: token, UserAgent: "nextrefuel-core/" + version, HTTP: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Client) do(ctx context.Context, method, path string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("user-agent", c.UserAgent)
	if body != nil {
		req.Header.Set("content-type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(data, &e)
		return fmt.Errorf("servidor respondeu %d: %s", resp.StatusCode, e.Error)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// Register cria a conta provisória desta máquina e devolve o token de envio. Na fase 1
// (ADR 0004) a conta nasce no celular e esta chamada sai.
func (c *Client) Register(ctx context.Context) (string, error) {
	var r struct {
		Token string `json:"collector_token"`
	}
	if err := c.do(ctx, "POST", "/register", []byte("{}"), &r); err != nil {
		return "", err
	}
	if r.Token == "" {
		return "", errors.New("servidor não devolveu o token")
	}
	return r.Token, nil
}

// PairStart pede um código de conexão (10 minutos, uso único). current é o código mostrado
// antes ("" se nenhum): se ainda estiver em aberto para a conta desta máquina, o servidor o
// devolve igual, com o mesmo vencimento; se já foi usado ou venceu, devolve um novo. Um
// servidor antigo ignora o corpo e sempre devolve um novo.
func (c *Client) PairStart(ctx context.Context, current string) (string, time.Time, error) {
	var r struct {
		Code      string    `json:"code"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	body := []byte("{}")
	if current != "" {
		body, _ = json.Marshal(map[string]string{"code": current})
	}
	if err := c.do(ctx, "POST", "/pair/start", body, &r); err != nil {
		return "", time.Time{}, err
	}
	if r.Code == "" {
		return "", time.Time{}, errors.New("servidor não devolveu o código")
	}
	return r.Code, r.ExpiresAt, nil
}

// ReportResult é a resposta do envio.
type ReportResult struct {
	Status string `json:"status"`
	Phones int    `json:"phones"`
}

func (c *Client) Report(ctx context.Context, body []byte) (ReportResult, error) {
	var r ReportResult
	err := c.do(ctx, "POST", "/v2/reports", body, &r)
	return r, err
}

// Phone é um celular da conta, como o servidor o mostra ao computador.
type Phone struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	ConnectedAt time.Time  `json:"connected_at"`
	LastSeenAt  *time.Time `json:"last_seen_at"`
	Push        bool       `json:"push"`
}

// Phones lista os celulares ligados à conta desta máquina.
func (c *Client) Phones(ctx context.Context) ([]Phone, error) {
	var r struct {
		Phones []Phone `json:"phones"`
	}
	err := c.do(ctx, "GET", "/v2/phones", nil, &r)
	return r.Phones, err
}

// Disconnect tira esta máquina da conta no servidor.
func (c *Client) Disconnect(ctx context.Context) error {
	return c.do(ctx, "DELETE", "/v2/machine", nil, nil)
}
