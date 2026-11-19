package clock

import "time"

// Clock abstrae la fuente temporal para permitir inyección determinista en casos de uso y pruebas
type Clock interface {
	Now() time.Time
}

// RealClock implementa Clock utilizando el reloj del sistema en UTC
type RealClock struct{}

func NewRealClock() *RealClock {
	return &RealClock{}
}

func (RealClock) Now() time.Time {
	return time.Now().UTC()
}

// FixedClock implementa Clock para pruebas deterministas
type FixedClock struct {
	currentTime time.Time
}

func NewFixedClock(t time.Time) *FixedClock {
	return &FixedClock{currentTime: t.UTC()}
}

func (f *FixedClock) Now() time.Time {
	return f.currentTime
}

func (f *FixedClock) Set(t time.Time) {
	f.currentTime = t.UTC()
}
