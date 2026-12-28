// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package fixed

import (
	"errors"
	"math/big"
)

// shareDecimals is how many decimals a share is written with: ten, so a partner's share of capital and sales in the millions loses no riyal
// (the owner, 26 Dec 2026, redix-api #226 D14).
const shareDecimals = 10

// Share is part of a whole, kept as both, so what is worked out from it is exact, and written as a percentage with ten decimals, 33.3333333333: a
// partner's share of the whole capital, or the project's profit rate (redix-api #226). A share of a whole of nothing is 0 (G1).
type Share struct{ part, whole int64 }

// ShareOf is part's share of whole.
func ShareOf(part, whole Number) Share { return Share{int64(part), int64(whole)} }

// rat is the share as a fraction, 0 for a whole of nothing.
func (s Share) rat() *big.Rat {
	if s.whole == 0 {
		return new(big.Rat)
	}
	return big.NewRat(s.part, s.whole)
}

// Of is the share of amount, rounded once to the halala, a half away from zero as Parse rounds: a partner's profit, their capital × the net profit
// ÷ the whole capital (D14), in halalas as every amount an entry holds, so what is due can be taken to the halala (the owner, 28 Dec 2026).
func (s Share) Of(amount Number) Number {
	of, _ := Parse(new(big.Rat).Mul(s.rat(), big.NewRat(int64(amount), scale)).FloatString(2))
	return of
}

// String writes the share as a percentage with ten decimals: 33.3333333333.
func (s Share) String() string {
	return new(big.Rat).Mul(s.rat(), big.NewRat(100, 1)).FloatString(shareDecimals)
}

// Float is the share as a fraction, for a sheet's cell formatted as a percentage: 0.333333333333.
func (s Share) Float() float64 {
	fraction, _ := s.rat().Float64()
	return fraction
}

// MarshalJSON writes the share as a JSON number, a percentage with ten decimals.
func (s Share) MarshalJSON() ([]byte, error) { return []byte(s.String()), nil }

// UnmarshalJSON reads a percentage, with any number of decimals: a report issued before shares had ten reads back as it was (BR-26).
func (s *Share) UnmarshalJSON(data []byte) error {
	percent, ok := new(big.Rat).SetString(string(data))
	if !ok {
		return errors.New("fixed: a share is a number")
	}
	fraction := percent.Quo(percent, big.NewRat(100, 1))
	if !fraction.Num().IsInt64() || !fraction.Denom().IsInt64() {
		return errTooLarge
	}
	*s = Share{fraction.Num().Int64(), fraction.Denom().Int64()}
	return nil
}
