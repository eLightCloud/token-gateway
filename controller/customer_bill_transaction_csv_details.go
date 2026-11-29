package controller

import (
	"strings"
	"time"

	"github.com/QuantumNous/new-api/model"
)

func customerBillCSVReconciliation(status string) string {
	switch status {
	case model.CustomerBillWalletVerified:
		return "钱包已核对"
	case model.CustomerBillWalletReview:
		return "钱包凭据待核对"
	case model.CustomerBillWalletBalancePending:
		return "钱包金额已核对，余额待确认"
	case model.CustomerBillSubscription:
		return "订阅支付"
	default:
		return ""
	}
}

func customerBillCSVWallet(tx model.CustomerBillTransaction, wallet model.CustomerBillRow, zone *time.Location) (amount, balance, reference, movements string) {
	if len(tx.Movements) == 0 {
		return wallet.Amount, wallet.Balance, wallet.Reference, ""
	}
	var refs, details []string
	for _, movement := range tx.Movements {
		refs = append(refs, movement.Reference)
		kind := customerBillKind(movement.Kind)
		if movement.Kind == "usage" {
			kind = "结算补扣"
		}
		details = append(details, strings.Join([]string{
			time.Unix(movement.At, 0).In(zone).Format(time.DateTime),
			kind, movement.Amount, movement.Balance, movement.Reference,
		}, " | "))
	}
	return tx.WalletAmount, tx.WalletBalance(), strings.Join(refs, " | "), strings.Join(details, "\n")
}


func customerBillAdjustmentMode(mode string) string {
	switch mode {
	case "add":
		return "调增"
	case "subtract":
		return "调减"
	case "override":
		return "设定余额"
	default:
		return ""
	}
}
