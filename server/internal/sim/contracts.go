package sim

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackwhelan/voidwright/server/internal/catalog"
	"github.com/jackwhelan/voidwright/server/internal/store"
)

const (
	contractEscrow      = "escrow:contracts"
	maxContractCredits  = 1e12
	maxContractQuantity = 100_000
	maxOpenContracts    = 10 // posted by one player
)

func isWholeInRange(v, lo, hi float64) bool {
	return isFinite(v) && v >= lo && v <= hi && math.Floor(v) == v
}

// moveEntries is a balanced ledger pair moving amt of asset between accounts (none when amt is 0).
func moveEntries(from, to, asset string, amt int64) []store.LedgerEntry {
	if amt <= 0 {
		return nil
	}
	return []store.LedgerEntry{
		{Account: from, Asset: asset, Debit: amt},
		{Account: to, Asset: asset, Credit: amt},
	}
}

func (w *World) saveContractLocked(ctx context.Context, ct *catalog.ContractItem) {
	if w.store != nil {
		w.saved("contract", w.store.SaveContract(ctx, *ct))
	}
}

// dropFinishedContractsLocked takes settled and cancelled contracts off the board. They stay in the database.
func (w *World) dropFinishedContractsLocked() {
	w.contracts = slices.DeleteFunc(w.contracts, func(ct catalog.ContractItem) bool {
		return ct.Status != "open" && ct.Status != "accepted"
	})
}

func (w *World) findContractLocked(raw json.RawMessage) (*catalog.ContractItem, *CmdError) {
	var c struct {
		ContractID string `json:"contractId"`
	}
	_ = json.Unmarshal(raw, &c)
	for i := range w.contracts {
		if w.contracts[i].ID == c.ContractID {
			return &w.contracts[i], nil
		}
	}
	return nil, &CmdError{Code: "NOT_FOUND", Message: "Contract not found."}
}

func (w *World) hasPublicDockLocked(sysID string) bool {
	if w.stars[sysID].HasCoreStation {
		return true
	}
	for _, st := range w.sharedStructures {
		if st.SystemID == sysID && st.AccessMode == catalog.AccessPublic {
			return true
		}
	}
	return w.hasPortLocked(nil, sysID)
}

func (w *World) createContractLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	var c struct {
		Kind              string             `json:"kind"`
		TargetSystemID    string             `json:"targetSystemId"`
		RewardCredits     float64            `json:"rewardCredits"`
		CollateralCredits float64            `json:"collateralCredits"`
		ResourceID        catalog.ResourceID `json:"resourceId"`
		Quantity          float64            `json:"quantity"`
		Title             string             `json:"title"`
	}
	if json.Unmarshal(raw, &c) != nil || !isWholeInRange(c.RewardCredits, 1, maxContractCredits) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid contract reward."}
	}
	// Even small rewards would add up, as a second pilot can finish one job after another.
	if w.newGuestLocked(ps) {
		return newGuestErr("post jobs")
	}
	if c.Kind == "move" {
		return w.createMoveLocked(ctx, ps, raw)
	}
	if !isWholeInRange(c.CollateralCredits, 0, maxContractCredits) {
		return &CmdError{Code: "INVALID_INPUT", Message: "Invalid contract collateral."}
	}
	if _, ok := w.stars[c.TargetSystemID]; !ok {
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown target system."}
	}

	// Reject terms that could never be fulfilled, and drop fields the kind does not use.
	switch c.Kind {
	case "haul":
		if _, ok := catalog.Resources[c.ResourceID]; !ok || !isWholeInRange(c.Quantity, 1, maxContractQuantity) {
			return &CmdError{Code: "INVALID_INPUT", Message: "Haul contracts need a resource and quantity."}
		}
		if !w.hasPublicDockLocked(c.TargetSystemID) {
			return &CmdError{Code: "INVALID_INPUT", Message: "Haul target has no public station to deliver to."}
		}
	case "bounty":
		if !isWholeInRange(c.Quantity, 1, maxContractQuantity) {
			return &CmdError{Code: "INVALID_INPUT", Message: "Bounties need a number of drones to destroy."}
		}
		alive := 0
		for _, dr := range w.ensureSystem(c.TargetSystemID).State.Drones {
			if !dr.Visitor {
				alive++
			}
		}
		if int(c.Quantity) > alive {
			return &CmdError{Code: "INVALID_INPUT", Message: fmt.Sprintf("Only %d drone(s) remain in that system.", alive)}
		}
		c.ResourceID = ""
	case "chart":
		if ps.Charted[c.TargetSystemID] {
			return &CmdError{Code: "INVALID_INPUT", Message: "You have already charted that system."}
		}
		c.ResourceID, c.Quantity = "", 0
	case "escort":
		if c.TargetSystemID == ps.CurrentSystemID {
			return &CmdError{Code: "INVALID_INPUT", Message: "Escort destination must be another system."}
		}
		c.ResourceID, c.Quantity = "", 0
	default:
		return &CmdError{Code: "INVALID_INPUT", Message: "Unknown contract kind."}
	}

	title := strings.TrimSpace(c.Title)
	if !w.mayNameLocked(ps) || title == "" || utf8.RuneCountInString(title) > 64 {
		title = plainTitle(c.Kind)
	} else if err := w.mayWriteLocked(ps, title, TextName); err != nil {
		return err
	}
	if err := w.canPostLocked(ps); err != nil {
		return err
	}

	reward := int64(c.RewardCredits)
	if ps.Player.Credits < reward {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: "Insufficient credits for contract escrow."}
	}
	ps.Player.Credits -= reward
	w.recordLedger(ctx, "contract_escrow", moveEntries("player:"+ps.ID, contractEscrow, "credits", reward))
	ct := catalog.ContractItem{
		ID: w.genID("ctr"), Kind: c.Kind, IssuerID: ps.ID, IssuerCallsign: ps.Callsign,
		OriginSystemID: ps.CurrentSystemID, TargetSystemID: c.TargetSystemID,
		ResourceID: c.ResourceID, Quantity: int(c.Quantity), RewardCredits: reward,
		CollateralCredits: int64(c.CollateralCredits),
		Status:            "open", Title: title, CreatedAtMs: time.Now().UnixMilli(),
	}
	w.contracts = append(w.contracts, ct)
	w.saveContractLocked(ctx, &ct)
	w.pushEvent(ps, "success", fmt.Sprintf("Job posted. %d cr are set aside until it is done.", reward))
	return nil
}

func (w *World) canPostLocked(ps *PlayerSession) *CmdError {
	posted := 0
	for _, ct := range w.contracts {
		if ct.IssuerID == ps.ID {
			posted++
		}
	}
	if posted >= maxOpenContracts {
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("You can have %d contracts at a time. Cancel one first.", maxOpenContracts)}
	}
	return nil
}

// contractEscrowLocked is every credit held for contracts that are not settled yet.
func (w *World) contractEscrowLocked() int64 {
	var n int64
	for _, ct := range w.contracts {
		switch ct.Status {
		case "open":
			n += ct.RewardCredits
		case "accepted":
			n += ct.RewardCredits + ct.CollateralCredits
		}
	}
	return n
}

func (w *World) acceptContractLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	ct, cerr := w.findContractLocked(raw)
	if cerr != nil {
		return cerr
	}
	if ct.Status != "open" || ct.IssuerID == ps.ID {
		return &CmdError{Code: "FORBIDDEN", Message: "Contract cannot be accepted."}
	}
	if err := w.mayAcceptLocked(ps, ct); err != nil {
		return err
	}
	if ct.Kind == "move" {
		return w.acceptMoveLocked(ctx, ps, ct)
	}
	if ps.Player.Credits < ct.CollateralCredits {
		return &CmdError{Code: "INSUFFICIENT_FUNDS", Message: fmt.Sprintf("Need %d cr collateral to accept.", ct.CollateralCredits)}
	}
	ps.Player.Credits -= ct.CollateralCredits
	w.recordLedger(ctx, "contract_collateral", moveEntries("player:"+ps.ID, contractEscrow, "credits", ct.CollateralCredits))
	aid, acs := ps.ID, ps.Callsign
	ct.AssigneeID, ct.AssigneeCallsign, ct.Status = &aid, &acs, "accepted"
	w.saveContractLocked(ctx, ct)
	return nil
}

// completeContractLocked verifies the work was done before paying out. Bounties
// are settled by creditDroneKillLocked on the final kill instead.
func (w *World) completeContractLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	ct, cerr := w.findContractLocked(raw)
	if cerr != nil {
		return cerr
	}
	if ct.Status != "accepted" || ct.AssigneeID == nil || *ct.AssigneeID != ps.ID {
		return &CmdError{Code: "FORBIDDEN", Message: "Not assigned to this contract."}
	}
	if ct.Kind == "move" {
		return w.workOnHaulLocked(ctx, ps, "DELIVER_HAUL", raw)
	}
	issuer := w.players[ct.IssuerID]
	if issuer == nil {
		return &CmdError{Code: "NOT_FOUND", Message: "Contract issuer no longer exists."}
	}
	targetName := w.stars[ct.TargetSystemID].Name

	var goods []store.LedgerEntry
	switch ct.Kind {
	case "haul":
		if ct.ResourceID == "" || ct.Quantity <= 0 {
			return &CmdError{Code: "FORBIDDEN", Message: "This contract has no delivery terms; cancel it instead."}
		}
		// Once no station there is open to all, being there is enough, or the issuer could close theirs and keep the deposit.
		docked := ps.Player.DockedStationID != nil && !isAboard(&ps.Player) || !w.hasPublicDockLocked(ct.TargetSystemID)
		if ps.CurrentSystemID != ct.TargetSystemID || ps.Player.JumpTransit != nil || !docked {
			return &CmdError{Code: "NOT_DOCKED", Message: "Dock in " + targetName + " to deliver."}
		}
		if ps.Player.Cargo[ct.ResourceID] < ct.Quantity {
			return &CmdError{Code: "INSUFFICIENT_ORE", Message: fmt.Sprintf("Delivery needs %d %s.", ct.Quantity, ct.ResourceID)}
		}
		ps.Player.Cargo[ct.ResourceID] -= ct.Quantity
		if ps.Player.Cargo[ct.ResourceID] <= 0 {
			delete(ps.Player.Cargo, ct.ResourceID)
		}
		issuer.addToWarehouse(ct.TargetSystemID, ct.ResourceID, ct.Quantity)
		w.pushEvent(issuer, "info", fmt.Sprintf("%d %s arrived in your warehouse in %s.", ct.Quantity, catalog.Resources[ct.ResourceID].Name, targetName))
		goods = moveEntries("player:"+ps.ID, "player:"+issuer.ID, string(ct.ResourceID), int64(ct.Quantity))
	case "chart":
		if !ps.Charted[ct.TargetSystemID] {
			return &CmdError{Code: "FORBIDDEN", Message: "Chart " + targetName + " first."}
		}
		issuer.Charted[ct.TargetSystemID] = true
	case "escort":
		for _, p := range []*PlayerSession{ps, issuer} {
			if p.CurrentSystemID != ct.TargetSystemID || p.Player.JumpTransit != nil {
				return &CmdError{Code: "OUT_OF_RANGE", Message: "You and " + issuer.Callsign + " must both be in " + targetName + "."}
			}
		}
	case "bounty":
		return &CmdError{Code: "FORBIDDEN", Message: fmt.Sprintf("%d/%d drones destroyed in %s. Bounties pay out on the final kill.",
			ps.BountyKills[ct.ID], ct.Quantity, targetName)}
	default:
		return &CmdError{Code: "FORBIDDEN", Message: "Unknown contract kind."}
	}
	w.settleContractLocked(ctx, ct, ps, issuer, goods)
	w.dropFinishedContractsLocked()
	return nil
}

// settleContractLocked pays the assignee their reward and returns their collateral.
func (w *World) settleContractLocked(ctx context.Context, ct *catalog.ContractItem, ps, issuer *PlayerSession, goods []store.LedgerEntry) {
	ct.Status = "completed"
	payout := ct.RewardCredits + ct.CollateralCredits
	ps.Player.Credits += payout
	delete(ps.BountyKills, ct.ID)
	w.recordLedger(ctx, "contract_payout", append(goods, moveEntries(contractEscrow, "player:"+ps.ID, "credits", ct.RewardCredits)...))
	w.recordLedger(ctx, "contract_collateral_return", moveEntries(contractEscrow, "player:"+ps.ID, "credits", ct.CollateralCredits))
	w.saveContractLocked(ctx, ct)
	w.pushEvent(ps, "success", fmt.Sprintf("Contract complete: %s (+%d cr).", ct.Title, ct.RewardCredits))
	w.savePlayerLocked(ctx, ps)
	if issuer != nil {
		w.pushEvent(issuer, "success", fmt.Sprintf("%s completed your contract: %s.", ps.Callsign, ct.Title))
		w.tellAwayLocked(issuer, "Your contract is finished", "Another pilot has done what you asked for.")
		w.savePlayerLocked(ctx, issuer)
	}
}

// cancelContractLocked lets the issuer withdraw a contract (reward refunded, any
// collateral returned) or the assignee abandon it (collateral forfeited, contract
// reopened), so escrow can never be stuck on work that is not going to happen.
func (w *World) cancelContractLocked(ctx context.Context, ps *PlayerSession, raw json.RawMessage) *CmdError {
	ct, cerr := w.findContractLocked(raw)
	if cerr != nil {
		return cerr
	}
	if ct.Kind == "move" {
		return w.cancelMoveLocked(ctx, ps, ct)
	}
	var assignee *PlayerSession
	if ct.Status == "accepted" && ct.AssigneeID != nil {
		assignee = w.players[*ct.AssigneeID]
	}
	switch {
	case ct.IssuerID == ps.ID && (ct.Status == "open" || ct.Status == "accepted"):
		ct.Status = "cancelled"
		ps.Player.Credits += ct.RewardCredits
		entries := moveEntries(contractEscrow, "player:"+ps.ID, "credits", ct.RewardCredits)
		if assignee != nil {
			assignee.Player.Credits += ct.CollateralCredits
			entries = append(entries, moveEntries(contractEscrow, "player:"+assignee.ID, "credits", ct.CollateralCredits)...)
			delete(assignee.BountyKills, ct.ID)
			w.pushEvent(assignee, "warn", fmt.Sprintf("%s withdrew the contract: %s.", ps.Callsign, ct.Title))
			w.savePlayerLocked(ctx, assignee)
		}
		w.recordLedger(ctx, "contract_refund", entries)
	case assignee == ps && assignee != nil:
		ct.Status, ct.AssigneeID, ct.AssigneeCallsign = "open", nil, nil
		delete(ps.BountyKills, ct.ID)
		if issuer := w.players[ct.IssuerID]; issuer != nil {
			issuer.Player.Credits += ct.CollateralCredits
			w.recordLedger(ctx, "contract_forfeit", moveEntries(contractEscrow, "player:"+issuer.ID, "credits", ct.CollateralCredits))
			w.pushEvent(issuer, "warn", fmt.Sprintf("%s abandoned your contract: %s.", ps.Callsign, ct.Title))
			w.savePlayerLocked(ctx, issuer)
		}
	default:
		return &CmdError{Code: "FORBIDDEN", Message: "You cannot cancel this contract."}
	}
	w.saveContractLocked(ctx, ct)
	w.dropFinishedContractsLocked()
	return nil
}

// creditDroneKillLocked counts a kill by the player (or their AI escort) toward
// their oldest accepted bounty in that system, paying it out on the final kill.
func (w *World) creditDroneKillLocked(playerID, sysID string) {
	ps := w.players[playerID]
	if ps == nil {
		return
	}
	for i := range w.contracts {
		ct := &w.contracts[i]
		if ct.Kind != "bounty" || ct.Status != "accepted" || ct.Quantity <= 0 || ct.TargetSystemID != sysID ||
			ct.AssigneeID == nil || *ct.AssigneeID != playerID {
			continue
		}
		ps.BountyKills[ct.ID]++
		ps.Dirty = true
		if kills := ps.BountyKills[ct.ID]; kills < ct.Quantity {
			w.pushEvent(ps, "info", fmt.Sprintf("Bounty progress: %d/%d drones (%s).", kills, ct.Quantity, ct.Title))
		} else {
			w.settleContractLocked(context.Background(), ct, ps, w.players[ct.IssuerID], nil)
			w.dropFinishedContractsLocked()
		}
		return
	}
}
