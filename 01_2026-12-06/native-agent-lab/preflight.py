"""Reference validation of externally authenticated policy decisions, not an authority."""
def ready(*,kind,authorized,policy_match,budget_reserved,hard_cap_required,hard_cap_available,runtime_verified,sandbox_verified):
    # Inputs must originate from authenticated runtime/ledger, never mission JSON.
    if any(type(x) is not bool for x in (authorized,policy_match,budget_reserved,hard_cap_required,hard_cap_available,runtime_verified,sandbox_verified)):return "BLOCKED"
    if kind not in ("deterministic","inference","exec"):return "BLOCKED"
    if not authorized or not policy_match or not runtime_verified:return "BLOCKED"
    if kind=="inference" and (not budget_reserved or hard_cap_required and not hard_cap_available):return "BLOCKED"
    if kind=="exec" and not sandbox_verified:return "BLOCKED"
    return "READY_FOR_EXISTING_GATE"
