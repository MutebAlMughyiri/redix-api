// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// MovementType is «نوع الحركة», whether an entry adds its amount to its table or takes it out, as lk_movement_type keeps it in the entry's own place
// (redix-api #211 D8). At «سحب مبلغ» it counts the amount × −1 while it is its table's minus column (findings row 517 R3).
type MovementType int64

// The movement types: none chosen yet, and the two an entry chooses from.
const (
	NotChosen MovementType = iota
	Plus
	Minus
)

var movementTypes = web.Enum{"none", "plus", "minus"}

// MovementTypes are the two an entry chooses from, in their order.
var MovementTypes = []MovementType{Plus, Minus}

// MovementNamed is the movement type name names, NotChosen when it names none.
func MovementNamed(name string) MovementType {
	value, _ := movementTypes.Parse(name)
	return MovementType(value)
}

// Name is the movement type's name, as the API writes it.
func (m MovementType) Name() string { return movementTypes[m] }

// Word is the key of the movement type's word: movement.plus.
func (m MovementType) Word() string { return "movement." + m.Name() }

// MarshalJSON writes the movement type by its name.
func (m MovementType) MarshalJSON() ([]byte, error) { return movementTypes.Write(int64(m)) }

// UnmarshalJSON reads the movement type by its name or its number.
func (m *MovementType) UnmarshalJSON(data []byte) error {
	value, err := movementTypes.Read(data)
	*m = MovementType(value)
	return err
}
