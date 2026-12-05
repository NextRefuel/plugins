package report

import (
	"fmt"
	"math"
	"time"
)

// Sent é o que o núcleo guarda do último envio, para comparar com a leitura nova.
type Sent struct {
	At      time.Time          `json:"at"`
	Windows map[string]float64 `json:"windows"` // percentual por janela
	Resets  map[string]int64   `json:"resets"`  // renovação em segundos Unix, por janela
	Days    map[string]string  `json:"days"`    // tokens arredondados por dia
}

// Snapshot resume um relatório no formato de comparação. readAt é o momento da leitura.
func Snapshot(r Report, readAt time.Time) Sent {
	s := Sent{At: readAt, Windows: map[string]float64{}, Resets: map[string]int64{}, Days: map[string]string{}}
	for _, w := range r.Windows {
		if w.Percent != nil {
			s.Windows[w.Key] = *w.Percent
		}
		if w.ResetsInS != nil {
			s.Resets[w.Key] = readAt.Unix() + *w.ResetsInS
		}
	}
	for _, d := range r.Days {
		s.Days[d.Date] = Short(d.Tokens) + "/" + Short(d.CacheRead)
	}
	return s
}

// Differs diz se a leitura nova muda algo visível no celular: um ponto percentual ou
// mais, uma renovação nova (mais de 2 minutos de diferença), uma janela que surgiu ou
// sumiu, ou o total arredondado de algum dia. É a mesma regra do servidor.
func Differs(old, cur Sent) bool {
	if len(old.Windows) != len(cur.Windows) || len(old.Resets) != len(cur.Resets) || len(old.Days) != len(cur.Days) {
		return true
	}
	for k, v := range cur.Windows {
		o, ok := old.Windows[k]
		if !ok || math.Abs(o-v) >= 1 {
			return true
		}
	}
	for k, v := range cur.Resets {
		o, ok := old.Resets[k]
		if !ok || abs(o-v) > 120 {
			return true
		}
	}
	for k, v := range cur.Days {
		if old.Days[k] != v {
			return true
		}
	}
	return false
}

// Short arredonda como o app mostra: 1.2K, 34.5M, 120M.
func Short(n int64) string {
	for _, u := range []struct {
		size   float64
		suffix string
	}{{1e9, "B"}, {1e6, "M"}, {1e3, "K"}} {
		if float64(n) >= u.size*0.99995 {
			v := float64(n) / u.size
			if v < 99.95 {
				return fmt.Sprintf("%.1f%s", v, u.suffix)
			}
			return fmt.Sprintf("%.0f%s", v, u.suffix)
		}
	}
	return fmt.Sprint(n)
}

func abs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}
