// SPDX-FileCopyrightText: (C) 2021 Nokia
// SPDX-FileCopyrightText: (C) 2024 Ian Oliver
// SPDX-License-Identifier: BSD-3-Clause-Clear

package operations

import (
	"fmt"

	"a10/logging"
	"a10/structures"
	"a10/utilities"
)

type hashablePartResult struct {
	ClaimID       string
	ClaimFooter   structures.ClaimFooter
	SessionID     structures.Session
	ElementID     string
	ExpectedValue structures.ExpectedValue
	Parameters    map[string]interface{}
	Message       string
	RuleName      string
	VerifiedAt    structures.Timestamp
	Result        structures.ResultValue
}

func checkClaimError(claim structures.Claim) (structures.ResultValue, string) {
	if isClaimError(claim) == true { // function from claims.go
		return structures.VerifyClaimErrorAttempt, fmt.Sprintf("Attempt to verify a claim error: %v", claim.ItemID)
	} else {
		return structures.UnsetResultValue, ""
	}
}

func checkRuleObjectExists(rule structures.Rule) (structures.ResultValue, string) {
	if rule.CallFunction == nil {
		return structures.RuleCallFailure, fmt.Sprintf("Requested rule %v has no call function", rule.Name)
	} else {
		return structures.UnsetResultValue, ""
	}
}

func getEV(claim structures.Claim, rule structures.Rule) (structures.ExpectedValue, error) {
	//fmt.Println("Step 2 - getting EV")

	// if the rule does need an EV, then we get it and return whatever comes back
	// if err is not nil then there was some error, usualy no EV for that E,P pair
	// but it could be something worse, eg: datalayer failure, but this is unlikely

	//fmt.Printf("  Rule needs EV is %v\n", rule.NeedsEV)

	if rule.NeedsEV == true {
		e := claim.Header.Element.ItemID
		p := claim.Header.Intent.ItemID
		n := claim.Header.EndpointName

		//fmt.Printf("    e = %v\n", claim.Header.Element.ItemID)
		//fmt.Printf("    p = %v\n", claim.Header.Intent.ItemID)
		//fmt.Printf("    n = %v\n", claim.Header.EndpointName)

		ev, err := GetExpectedValueByElementAndPolicy(e, p, n)

		//fmt.Printf("  GET EV error=%v,  ev=%v\n", err, ev)

		return ev, err
	}

	// didn't need and EV, so nothing to report
	return structures.ExpectedValue{}, nil
}

// evaluateRule checks the claim, fetches the expected value the rule needs
// (via getev) and runs the rule. It returns the expected value that was used,
// so it can be stored in the result, together with the outcome and message.
func evaluateRule(claim structures.Claim, rule structures.Rule, session structures.Session, rps map[string]interface{},
	getev func(structures.Claim, structures.Rule) (structures.ExpectedValue, error)) (structures.ExpectedValue, structures.ResultValue, string) {

	var ev structures.ExpectedValue

	returnedRV, returnedMSG := checkClaimError(claim)

	// if we are still unset then we proceed with the verification
	if returnedRV == structures.UnsetResultValue {
		// Assign (not :=) so the expected value is returned and stored in the
		// result. Declaring a new ev here would hide the outer one and every
		// result would be saved with an empty expected value (issues #33, #51).
		var err error
		ev, err = getev(claim, rule)
		if err != nil {
			returnedRV = structures.MissingExpectedValue
			returnedMSG = fmt.Sprintf("Rule %v requires an expected value for e,p pair %v and %v and one was not found: %v", rule.Name, claim.Header.Element.ItemID, claim.Header.Intent.ItemID, err)
		} else {
			aCALL := rule.CallFunction
			returnedRV, returnedMSG, err = aCALL(claim, rule.Name, ev, session, rps)
			if err != nil {
				returnedRV = structures.VerifyCallFailure
				returnedMSG = fmt.Sprintf("Rule %v call failed with message %v and error %v", rule.Name, returnedMSG, err) // this should be the returnedMSG form the line above
			}
		}
	}

	return ev, returnedRV, returnedMSG
}

func Verify(claim structures.Claim, rule structures.Rule, session structures.Session, rps map[string]interface{}) (string, structures.ResultValue, error) {

	eid := claim.Header.Element.ItemID

	// Steps 0-3: check the claim, fetch the expected value and run the rule
	ev, returnedRV, returnedMSG := evaluateRule(claim, rule, session, rps, getEV)

	// Step 4 ******************************************************
	//fmt.Println("Step 4")

	verifiedAt := utilities.MakeTimestamp()

	// Step 5 ******************************************************

	// A signing failure leaves the footer empty; the result is stored anyway and the
	// failure is logged against it once it has an ID (Step 6, #160).
	footer, signerr := hashAndSignResult(hashablePartResult{claim.ItemID, claim.Footer, session, eid, ev, rps, returnedMSG, rule.Name, verifiedAt, returnedRV})
	r := structures.Result{"", claim.ItemID, claim.Footer, session, eid, ev, rps, returnedMSG, rule.Name, verifiedAt, returnedRV, footer}

	// Step 6 ******************************************************
	// This actually returns and error back which should be handled by the caller

	sid := session.ItemID

	rid, err := AddResult(r) // cid a string with the claim ID
	if err != nil {
		return "", structures.NoResult, fmt.Errorf("Error adding result, session %v might still be open: %v", sid, err)
	}
	if signerr != nil {
		logging.MakeLogEntry("R", "sign/FAILED", rid, "result", fmt.Sprintf("footer not signed: %v", signerr))
	}

	// Step 7 ******************************************************
	// This actually returns and error back which should be handled by the caller

	sderr := AddResultToSession(sid, rid)
	if sderr != nil {
		return rid, returnedRV, fmt.Errorf("Result %v stored but not added to session %v: %w", rid, sid, sderr)
	}

	// Step 8 ******************************************************

	return rid, returnedRV, nil
}
