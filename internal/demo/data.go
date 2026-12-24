package demo

import (
	"time"

	"github.com/Victor-Novakoski/rastreia/internal/delivery"
)

// Who has each sample: an index of drivers, or none.
const (
	none   = -1
	first  = 0 // the one with today's route
	second = 1
)

// Everyone here is made up; the e-mails are in a domain reserved for examples.
var drivers = []struct{ name, email string }{
	first:  {"Carlos Exemplo", "carlos.demo@example.com"},
	second: {"Marina Exemplo", "marina.demo@example.com"},
}

// place is a well-known public address of São Paulo.
type place struct {
	street, number, district, postalCode string
	lat, lng                             float64
}

var (
	masp        = place{"Avenida Paulista", "1578", "Bela Vista", "01310200", -23.561414, -46.655881}
	japanHouse  = place{"Avenida Paulista", "52", "Bela Vista", "01310900", -23.570947, -46.644640}
	itau        = place{"Avenida Paulista", "149", "Bela Vista", "01311000", -23.570281, -46.645627}
	ims         = place{"Avenida Paulista", "2424", "Consolação", "01310300", -23.556240, -46.662370}
	library     = place{"Rua da Consolação", "94", "Consolação", "01302000", -23.547480, -46.642310}
	ccbb        = place{"Rua Álvares Penteado", "112", "Centro", "01012000", -23.547560, -46.634640}
	market      = place{"Rua da Cantareira", "306", "Centro", "01024900", -23.541800, -46.629400}
	pinacoteca  = place{"Praça da Luz", "2", "Luz", "01120010", -23.534290, -46.633900}
	theatre     = place{"Praça Ramos de Azevedo", "S/N", "República", "01037010", -23.545270, -46.638670}
	football    = place{"Praça Charles Miller", "S/N", "Pacaembu", "01234010", -23.547620, -46.664980}
	sesc        = place{"Rua Clélia", "93", "Água Branca", "05042000", -23.525850, -46.683450}
	culture     = place{"Rua Vergueiro", "1000", "Liberdade", "01504000", -23.571160, -46.639940}
	soundMuseum = place{"Avenida Europa", "158", "Jardim Europa", "01449000", -23.573700, -46.670600}
	ohtake      = place{"Rua Coropés", "88", "Pinheiros", "05426010", -23.560650, -46.693980}
)

// step is one status of a sample's history, ago before the seed runs.
type step struct {
	status string
	ago    time.Duration
	note   string
}

type sample struct {
	name, email string
	place       place
	driver      int
	inRoute     bool // today's route, in the order the samples are listed
	history     []step
}

// samples lists the deliveries. Each history follows the transitions of
// internal/delivery, oldest first.
func samples(now time.Time) []sample {
	const day = 24 * time.Hour
	// What was delivered today cannot fall on yesterday just after midnight.
	y, m, d := now.Date()
	today := min(30*time.Minute, now.Sub(time.Date(y, m, d, 0, 0, 0, 0, now.Location())))

	pending := func(ago time.Duration) step { return step{status: delivery.StatusPending, ago: ago} }
	picked := func(ago time.Duration) step { return step{status: delivery.StatusPickedUp, ago: ago} }
	transit := func(ago time.Duration) step { return step{status: delivery.StatusInTransit, ago: ago} }
	done := func(ago time.Duration) step { return step{status: delivery.StatusDelivered, ago: ago} }

	return []sample{
		// Today's route of the first driver.
		{"Ana Ficticia", "ana@example.com", masp, first, true,
			[]step{pending(2 * day), picked(day), transit(3 * time.Hour), done(today)}},
		{"Bruno Modelo", "bruno@example.com", ims, first, true,
			[]step{pending(2 * day), picked(day), transit(3 * time.Hour)}},
		{"Clara Amostra", "clara@example.com", library, first, true,
			[]step{pending(3 * day), picked(day), transit(3 * time.Hour)}},
		{"Diego Teste", "diego@example.com", ccbb, first, true,
			[]step{pending(day), picked(5 * time.Hour), transit(3 * time.Hour)}},
		{"Elisa Exemplo", "elisa@example.com", market, first, true,
			[]step{pending(day), picked(4 * time.Hour)}},
		{"Fabio Ficticio", "fabio@example.com", pinacoteca, first, true,
			[]step{pending(day), picked(4 * time.Hour)}},

		// History.
		{"Gabriela Modelo", "gabriela@example.com", theatre, second, false,
			[]step{pending(19 * day), picked(18 * day), transit(18*day - 2*time.Hour), done(18*day - 5*time.Hour)}},
		{"Heitor Amostra", "heitor@example.com", football, first, false,
			[]step{pending(15 * day), picked(14 * day), transit(14*day - time.Hour), done(14*day - 4*time.Hour)}},
		{"Isabela Teste", "isabela@example.com", sesc, second, false,
			[]step{pending(11 * day), picked(10 * day), transit(10*day - time.Hour), done(10*day - 6*time.Hour)}},
		{"Joao Exemplo", "joao@example.com", culture, second, false,
			[]step{pending(7 * day), picked(6 * day), transit(6*day - time.Hour), done(6*day - 3*time.Hour)}},
		{"Karina Ficticia", "karina@example.com", soundMuseum, second, false,
			[]step{pending(4 * day), picked(3 * day), transit(3*day - time.Hour), {
				status: delivery.StatusFailed, ago: 3*day - 4*time.Hour,
				note: "Destinatário ausente, sem ninguém para receber.",
			}}},

		// Still to be picked up; the last two wait for a driver.
		{"Lucas Modelo", "lucas@example.com", ohtake, second, false, []step{pending(20 * time.Hour)}},
		{"Mariana Amostra", "mariana@example.com", japanHouse, none, false, []step{pending(5 * time.Hour)}},
		{"Nelson Teste", "nelson@example.com", itau, none, false, []step{pending(2 * time.Hour)}},
	}
}
