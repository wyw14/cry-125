package model

import (
	"fmt"
	"math"
	"time"
)

type CavernPhase string

const (
	CavernIdle        CavernPhase = "idle"
	CavernPreparing   CavernPhase = "preparing"
	CavernCharging    CavernPhase = "charging"
	CavernDischarging CavernPhase = "discharging"
	CavernSettling    CavernPhase = "settling"
	CavernEmergency   CavernPhase = "emergency"
)

type ThermalState struct {
	PressureBar   float64   `json:"pressure_bar"`
	TemperatureC  float64   `json:"temperature_c"`
	WaterPPM      float64   `json:"water_ppm"`
	MassFlowKgS   float64   `json:"mass_flow_kg_s"`
	ObservedAt    time.Time `json:"observed_at"`
	StateRevision string    `json:"state_revision"`
	OperationID   string    `json:"operation_id,omitempty"`
	Generation    uint64    `json:"generation"`
}

func (t ThermalState) Validate() error {
	values := []float64{t.PressureBar, t.TemperatureC, t.WaterPPM, t.MassFlowKgS}
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("thermal state contains a non-finite value")
		}
	}
	if t.PressureBar <= 0 {
		return fmt.Errorf("pressure must be positive")
	}
	if t.ObservedAt.IsZero() {
		return fmt.Errorf("observation time is required")
	}
	if t.StateRevision == "" {
		return fmt.Errorf("state revision is required")
	}
	return nil
}

type Cavern struct {
	Identity
	Name       string       `json:"name"`
	SiteID     string       `json:"site_id"`
	Phase      CavernPhase  `json:"phase"`
	Generation uint64       `json:"generation"`
	ActiveID   string       `json:"active_operation_id,omitempty"`
	Thermal    ThermalState `json:"thermal"`
	HoldReason string       `json:"hold_reason,omitempty"`
}

func NewCavern(name, siteID string, now time.Time) Cavern {
	identity := NewIdentity(now)
	return Cavern{
		Identity: identity,
		Name:     name,
		SiteID:   siteID,
		Phase:    CavernIdle,
		Thermal: ThermalState{
			PressureBar:   80,
			TemperatureC:  32,
			WaterPPM:      15,
			ObservedAt:    now.UTC(),
			StateRevision: identity.Revision,
		},
	}
}

func (c Cavern) Validate() error {
	if err := c.Identity.Validate(); err != nil {
		return err
	}
	if c.Name == "" || c.SiteID == "" {
		return fmt.Errorf("cavern name and site are required")
	}
	if !validCavernPhase(c.Phase) {
		return fmt.Errorf("unsupported cavern phase %q", c.Phase)
	}
	return c.Thermal.Validate()
}

func (c Cavern) Begin(operationID string, mode OperationMode, now time.Time) (Cavern, error) {
	if c.Phase != CavernIdle {
		return c, fmt.Errorf("cavern %s is not idle", c.ID)
	}
	if operationID == "" {
		return c, fmt.Errorf("operation id is required")
	}
	c.Generation++
	c.ActiveID = operationID
	c.Phase = CavernPreparing
	c.HoldReason = ""
	c.Identity = c.Identity.Next(now)
	c.Thermal.OperationID = operationID
	c.Thermal.Generation = c.Generation
	if mode != ModeCharge && mode != ModeDischarge {
		return c, fmt.Errorf("unsupported operation mode")
	}
	return c, nil
}

func (c Cavern) Activate(mode OperationMode, now time.Time) (Cavern, error) {
	if c.Phase != CavernPreparing {
		return c, fmt.Errorf("cavern is not preparing")
	}
	if mode == ModeCharge {
		c.Phase = CavernCharging
	} else if mode == ModeDischarge {
		c.Phase = CavernDischarging
	} else {
		return c, fmt.Errorf("unsupported operation mode")
	}
	c.Identity = c.Identity.Next(now)
	return c, nil
}

func (c Cavern) UpdateThermal(state ThermalState, now time.Time) (Cavern, error) {
	if err := state.Validate(); err != nil {
		return c, err
	}
	if c.ActiveID != "" && state.OperationID != c.ActiveID {
		return c, fmt.Errorf("sample belongs to another operation")
	}
	if state.Generation != c.Generation && c.Generation != 0 {
		return c, fmt.Errorf("sample belongs to stale generation")
	}
	c.Thermal = state
	c.Identity = c.Identity.Next(now)
	return c, nil
}

func (c Cavern) Emergency(reason string, now time.Time) Cavern {
	c.Phase = CavernEmergency
	c.HoldReason = reason
	c.Identity = c.Identity.Next(now)
	return c
}

func validCavernPhase(phase CavernPhase) bool {
	switch phase {
	case CavernIdle, CavernPreparing, CavernCharging, CavernDischarging, CavernSettling, CavernEmergency:
		return true
	default:
		return false
	}
}
