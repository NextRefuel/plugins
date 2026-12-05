package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"nextrefuel.dev/plugins/core/internal/server"
	"nextrefuel.dev/plugins/core/internal/store"
)

// Phones mostra, em Markdown, os celulares ligados à conta desta máquina. Sem celular,
// orienta a usar /nextrefuel:init. Aproveita para atualizar a contagem guardada, que decide
// se o código aparece ao abrir uma sessão.
func Phones(provider string, stdout io.Writer) error {
	if products[provider] == "" {
		provider = "claude"
	}
	pt := portuguese()
	m, _ := store.LoadMachine()
	token, err := store.LoadSecret("token")
	if err != nil || m.Server == "" {
		// Sem conexão ainda: não cria conta só para listar.
		fmt.Fprint(stdout, phonesText(provider, nil, time.Now(), pt))
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	phones, err := server.New(server.URL(m.Server), token, Version).Phones(ctx)
	if errors.Is(err, server.ErrUnauthorized) {
		store.Forget()
		fmt.Fprint(stdout, phonesText(provider, nil, time.Now(), pt))
		return nil
	}
	if err != nil {
		store.Log("celulares: %v", err)
		// Mensagem para a pessoa, não o erro técnico: a CLI mostra a saída como está.
		fmt.Fprint(stdout, map[bool]string{
			true:  "**NextRefuel:** não foi possível consultar os celulares agora. Tente de novo em instantes.\n",
			false: "**NextRefuel:** could not check the phones right now. Please try again in a moment.\n",
		}[pt])
		return nil
	}
	m.Phones, m.PhonesKnown = len(phones), true
	store.SaveMachine(m)
	fmt.Fprint(stdout, phonesText(provider, phones, time.Now(), pt))
	return nil
}

func phonesText(provider string, phones []server.Phone, now time.Time, pt bool) string {
	product := products[provider]
	init := "rode `" + initCommand[provider] + "`"
	if !pt {
		init = "run `" + initCommand[provider] + "`"
	}
	var b strings.Builder
	if len(phones) == 0 {
		if pt {
			fmt.Fprintf(&b, "**NextRefuel: nenhum celular conectado**\n\n"+
				"Este computador ainda não envia o uso do %s para nenhum celular.\n\n"+
				"Para conectar:\n"+
				"1. Instale e abra o app NextRefuel no celular.\n"+
				"2. Aqui no computador, %s para receber o código de conexão.\n"+
				"3. No app, toque em **Configurar** no %s e digite o código.\n", product, init, product)
		} else {
			fmt.Fprintf(&b, "**NextRefuel: no phone connected**\n\n"+
				"This computer is not sending your %s usage to any phone yet.\n\n"+
				"To connect:\n"+
				"1. Install and open the NextRefuel app on your phone.\n"+
				"2. On this computer, %s to get the connection code.\n"+
				"3. In the app, tap **Set up** on %s and enter the code.\n", product, init, product)
		}
		return b.String()
	}
	if pt {
		fmt.Fprintf(&b, "**NextRefuel: celulares conectados (%d)**\n\n", len(phones))
		b.WriteString("| Celular | Identificador | Conectado em | Última atividade | Notificações |\n|---|---|---|---|---|\n")
	} else {
		fmt.Fprintf(&b, "**NextRefuel: connected phones (%d)**\n\n", len(phones))
		b.WriteString("| Phone | Identifier | Connected on | Last activity | Notifications |\n|---|---|---|---|---|\n")
	}
	for _, p := range phones {
		name := strings.TrimSpace(strings.NewReplacer("|", "/", "`", "'", "\n", " ", "\r", " ").Replace(p.Name))
		if name == "" {
			name = map[bool]string{true: "Celular sem nome", false: "Unnamed phone"}[pt]
		}
		push := map[bool]string{true: "ativas", false: "desligadas"}[p.Push]
		if !pt {
			push = map[bool]string{true: "on", false: "off"}[p.Push]
		}
		fmt.Fprintf(&b, "| %s | `%s` | %s | %s | %s |\n", name, shortID(p.ID),
			p.ConnectedAt.Local().Format("02/01/2006 15:04"), ago(p.LastSeenAt, now, pt), push)
	}
	if pt {
		fmt.Fprintf(&b, "\nO identificador é o mesmo que aparece em **Conexões**, no app. Para conectar outro celular, %s.\n", init)
	} else {
		fmt.Fprintf(&b, "\nThe identifier matches the one under **Connections** in the app. To connect another phone, %s.\n", init)
	}
	return b.String()
}

// shortID mostra o começo do identificador do servidor, o bastante para distinguir dois
// celulares do mesmo modelo.
func shortID(id string) string {
	if len(id) > 6 {
		id = id[:6]
	}
	return strings.ToUpper(id)
}

func ago(t *time.Time, now time.Time, pt bool) string {
	if t == nil || t.IsZero() {
		return map[bool]string{true: "nenhuma ainda", false: "none yet"}[pt]
	}
	d := now.Sub(*t)
	unit := func(n int, one, many string) string {
		if n == 1 {
			return one
		}
		return many
	}
	switch {
	case d < time.Minute:
		return map[bool]string{true: "agora", false: "just now"}[pt]
	case d < time.Hour:
		n := int(d.Minutes())
		if pt {
			return fmt.Sprintf("há %d min", n)
		}
		return fmt.Sprintf("%d min ago", n)
	case d < 48*time.Hour:
		n := int(d.Hours())
		if pt {
			return fmt.Sprintf("há %d %s", n, unit(n, "hora", "horas"))
		}
		return fmt.Sprintf("%d %s ago", n, unit(n, "hour", "hours"))
	default:
		n := int(d.Hours() / 24)
		if pt {
			return fmt.Sprintf("há %d dias", n)
		}
		return fmt.Sprintf("%d days ago", n)
	}
}
