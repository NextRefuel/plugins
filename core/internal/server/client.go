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
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Default é o servidor de produção. NEXTREFUEL_SERVER troca (testes, servidor local).
// Até o domínio nextrefuel.dev existir, é o endereço do Worker; depois, api.nextrefuel.dev
// aponta para o mesmo Worker (ADR 0001) e esta linha muda.
const Default = "https://token-widget-server.henrique-messiasit.workers.dev"

// known são os únicos servidores que recebem o token do computador, fora a própria máquina
// (testes): PROD, HML e DEV. Os endereços de nextrefuel.dev entram aqui só depois da compra
// do domínio: até lá, outra pessoa poderia registrá-lo.
var known = map[string]bool{
	Default: true,
	"https://nextrefuel-api-hml.henrique-messiasit.workers.dev": true,
	"https://nextrefuel-api-dev.henrique-messiasit.workers.dev": true,
}

// StatusError: o servidor respondeu com erro (fora o 401).
type StatusError struct {
	Code    int
	Message string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("servidor respondeu %d: %s", e.Code, e.Message)
}

// ErrUnauthorized: o servidor não reconhece mais o token (computador desconectado no app
// ou conta excluída). O núcleo apaga a conexão local.
var ErrUnauthorized = errors.New("não autorizado")

type Client struct {
	Base      string
	Token     string
	UserAgent string
	HTTP      *http.Client
}

// URL escolhe o servidor: a variável, o gravado na conexão, ou o padrão. Só vale um servidor
// do NextRefuel (ou a própria máquina, para testes): o token do computador vai em cada envio.
func URL(saved string) string {
	if v := strings.TrimRight(os.Getenv("NEXTREFUEL_SERVER"), "/"); v != "" && Safe(v) {
		return v
	}
	if saved != "" && Safe(saved) {
		return saved
	}
	return Default
}

// Safe diz se o endereço pode receber o token: um dos servidores conhecidos, exatamente como
// está na lista, ou http em localhost/127.0.0.1/[::1].
func Safe(raw string) bool {
	if known[raw] {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil {
		return false
	}
	host := u.Hostname()
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// noRedirect: a API nunca redireciona. Seguir um redirecionamento levaria o token (mesmo
// domínio) ou o relatório a um endereço fora da lista; a resposta 3xx vira erro em do().
func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// Formatos do que o servidor devolve. Nada fora disso chega à tela nem ao modelo de IA.
var (
	codePattern    = regexp.MustCompile(`^[0-9A-Z]{4}-[0-9A-Z]{4}$`)
	tokenPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{20,200}$`)
	versionPattern = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)
)

// CleanName deixa o nome de um celular só com letras, números, espaço e pontuação simples,
// até 40 caracteres. O nome é escrito pelo dono do celular e aparece no terminal e no
// contexto do modelo de IA: nada de controle, Markdown, tabela ou sequência de terminal.
func CleanName(name string) string {
	var b strings.Builder
	space := false
	n := 0
	for _, r := range name {
		ok := unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.M, r) || strings.ContainsRune(" ._'’()+&-", r)
		if !ok || unicode.IsSpace(r) {
			r = ' '
		}
		if r == ' ' {
			if space || b.Len() == 0 {
				continue
			}
			space = true
		} else {
			space = false
		}
		if n == 40 {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

// IsNetwork diz se o erro veio da rede ou do servidor (fora do ar, 5xx, 429), e não de algo
// desta máquina.
func IsNetwork(err error) bool {
	var ne net.Error
	var ue *url.Error
	var se *StatusError
	return errors.As(err, &ne) || errors.As(err, &ue) || errors.As(err, &se) || errors.Is(err, context.DeadlineExceeded)
}

func New(base, token, version string) *Client {
	return &Client{Base: base, Token: token, UserAgent: "nextrefuel-core/" + version, HTTP: &http.Client{Timeout: 10 * time.Second, CheckRedirect: noRedirect}}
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
		return &StatusError{Code: resp.StatusCode, Message: e.Error}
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
	if !tokenPattern.MatchString(r.Token) {
		return "", errors.New("servidor não devolveu um token válido")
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
	if !codePattern.MatchString(r.Code) {
		return "", time.Time{}, errors.New("servidor não devolveu um código válido")
	}
	return r.Code, r.ExpiresAt, nil
}

// ReportResult é a resposta do envio.
type ReportResult struct {
	Status string `json:"status"`
	Phones int    `json:"phones"`
	// PluginLatest é a versão mais nova dos plugins, para o aviso de atualização; "" se o
	// servidor não informa.
	PluginLatest string `json:"plugin_latest"`
}

func (c *Client) Report(ctx context.Context, body []byte) (ReportResult, error) {
	var r ReportResult
	err := c.do(ctx, "POST", "/v2/reports", body, &r)
	if !versionPattern.MatchString(r.PluginLatest) {
		r.PluginLatest = ""
	}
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
