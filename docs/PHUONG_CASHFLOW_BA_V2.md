# BA — Phường và dòng tiền end-to-end (V2)

Trạng thái: đặc tả mục tiêu / gap audit, không phải xác nhận đã triển khai. Ngày 2026-12-12.
Phạm vi: người tham gia phường, nhập qua ChatGPT MCP/web, lịch, báo cáo, dòng tiền thực tế. Không vận hành thu hộ.

## 1. Nguyên tắc bất biến

- Một sự kiện tiền thật chỉ được hạch toán một lần, nguồn chuyên biệt (phường, khoản vay, trả nợ, phải thu, thu chi thông thường). Không sao chép sang transaction chung.
- Dự kiến không làm thay đổi số dư thực, không được tự đánh dấu đã nhận/đóng chỉ vì đến hạn.
- Tiền lĩnh không phải thu nhập kinh doanh; vay nhận tiền không phải thu nhập; hoàn gốc cho vay không phải thu nhập. Phải phân biệt dòng tiền, nghĩa vụ và kết quả lãi/lỗ.
- VND là số nguyên. Ngày nghiệp vụ là ngày lịch Việt Nam (UTC+7), không chuyển lệch do UTC. Ngày lịch kỳ khác ngày thực giao dịch.
- Không suy đoán số kỳ, ngày bắt đầu, kỳ lĩnh, số tiền đã đóng, mức lãi chưa biết. Thiếu dữ liệu thì lưu nháp với trường null và nguồn/độ chắc chắn, không ghi vào sổ thực.
- Tất cả API, MCP, web và báo cáo dùng cùng kết quả tính từ backend. Frontend không tự tạo nghiệp vụ khác với backend. Nếu giữ engine offline, dùng bộ fixture chung, đối soát version/revision và kết quả từng kỳ.
- Không tuyên bố lãi/lỗ toàn dây khi thiếu lịch sử góp/lĩnh hoặc chưa kết thúc. Không mặc định tiền góp đã được thanh toán vì kỳ đã qua.

## 2. Mô hình dữ liệu mục tiêu

| Entity | Trường chính / ý nghĩa |
|---|---|
| PhuongGroup | groupId, organizer, status=draft/active/paused/closed, contributionPerShare, scheduleRule, totalRounds nullable, anchorDate, anchorRound, revision, currency |
| PhuongShare | shareId, groupId, shareIndex, expectedPayoutRound nullable, expectedGross nullable, expectedNet nullable, expectedWithheld nullable, expectedIncrement nullable; actual payout derived from ledger |
| ScheduleRule | exactly one: intervalDays positive integer; intervalMonths positive integer; monthlyDays sorted unique (vd [2,12,22]); explicitDates sorted unique. Anchor date + anchor round are explicit. Calendar short month policy explicit |
| PhuongRound | derived stable key groupId + round; scheduledDate, baseDue, interestDue, grossDue, actualPaid, withheldActual, outstanding; plan and actual separate |
| PhuongEvent | eventId, groupId, round, shareId when payout, kind=contribution/payout/fee, effectiveDate, createdAt, actualAmount, amountBasis=net/gross for payout input, grossPayout, withheldContribution, netPayout, postPayoutIncrement nullable, evidenceRef, requestKey, revision |
| CashProjection | sourceType, sourceId, round, shareId, direction, expectedCash, dueDate, status, certainty. Derived, not an independent duplicate cash event |

Draft may omit totalRounds/anchor date; show only verified facts and explicit known dates. Active scheduling needs anchor, rule and positive contribution. Unknown end date stays null; bounded horizon only when permitted, label incomplete. Do not synthesize historical rounds or receipts to make draft complete. Existing single-share data must migrate without changing actual cash or inventing terms.

## 3. Input → validation → calculation → output

Chat/MCP/web → normalize intent and fields → resolve IDs (no ambiguous names) → identify planned versus actual, round and scheduled date → validate amounts and calendar → display/return normalized result → transactional command (idempotency + revision + audit) → derive schedule and ledger projections → one reporting contract for UI/MCP → read-after-write.

Input distinctions:
- "Sắp lấy", "dự kiến", "ngày ... sẽ lấy": create/update payout plan, not actual event.
- "Đã lấy", "đã đóng": actual event only when amount/date/round/group sufficient; resolve which share for payout.
- "Thực nhận 140tr đã trừ tiền đóng": amountBasis=net, expectedNet or netPayout=140m. Unknown withheld is null, never inferred from base unless explicitly confirmed. Suppress separate projected outgoing for the portion confirmed included; if full coverage confirmed, remaining current-round expected cash out=0. Distinguish full/partial/unknown coverage. Gross payout is unknown until net + confirmed withheld can be reconciled.
- Correction to plan is an atomic update using stable key, not an unrelated additional plan. Correction to actual is audited reversal/replacement, not silent deletion or duplicate income.
- Existing manual cash plans need explicit mapping by source ID, not title or guessed amount. When migrating, link/supersede matching legacy plans atomically. Do not count manual plan + generated schedule.
- Repeated requestKey returns original result; reject same key with different normalized payload. Duplicate share payout must fail even with different requestKey. Partial contributions allowed; validate overpayment separately, never hide it via max(0) alone.

## 4. Date rules

- Fixed days: date(round) = anchorDate + (round-anchorRound) × intervalDays calendar days.
- Calendar months: use original anchor day with clamp to last day of target month; never chain clamped dates.
- Monthly fixed days [2,12,22]: next 2/12/22 in each month; 22 Dec → 2 Jan (11 days), not +10 days. Preserve exact agreement.
- A calendar quarter on day 20: 20/10/2026 → 20/01/2027 → 20/04/2027. 90-day schedule differs.
- A known payout date can anchor its known round, not automatically anchor round 1. Reject mismatched round/date schedule unless explicit exception/reschedule. Actual paid date may differ; allocate to the identified contractual round.
- EndDate = schedule(totalRounds); remaining periods after round r = totalRounds-r, not number of owned shares. Distinguish scheduled rounds remaining, unpaid past rounds, and unclaimed shares. No end date if totalRounds unknown.

## 5. Amount rules

For round r:
- Base = contributionPerShare × number of owned active shares (or explicit per-share base, if contract differs).
- Increment = sum of confirmed per-round increments from payouts whose effectiveFromRound <= r. Default effectiveFromRound = actualPayoutRound+1 for this example agreement. Planned increments are scenario only; never rewrite historical actuals.
- GrossDue = Base + Increment.
- ActualPaid = sum of allocated external contribution cash; WithheldActual = sum of deductions recorded against same round. Outstanding = GrossDue - ActualPaid - WithheldActual. If negative, flag overpayment or separately approved credit; do not silently erase.
- At payout round only, netPayout = grossPayout - withheldContribution (and other confirmed deductions if supported). net input must not be deducted again. A withheld contribution reduces obligation, but is not another cash outflow.
- Forecast separates confirmed actual-state obligation from scenario obligation based on expected payout; after payout confirmed, use actual increment. If increment unknown, show uncertainty and known minimum; don't invent 0 as confirmed.
- Planned external due subtracts actual settlements and confirmed expected withholding, capped by outstanding. If full net coverage declared, do not show another payment. Missing expected net/gross/coverage flagged, not a fabricated cash amount.
- Cash actual = sum actual cash in - sum actual cash out. Payout uses actual net; contributions use externally paid amount. No contribution withheld twice.
- Financial lifecycle net = sum actual net payouts - actual external contributions - external fees. Equivalently gross payouts - total contributions (including withheld) - external fees, provided amounts complete and gross reconciled. Do not subtract interest or fees again if already in contribution or net payout. Positive interim net is not lifetime profit.
- Forecast closing cash = opening cash + actual cash movement + future projected cash net, each date/source only once. Actual balances require known opening snapshot and complete movements. Past overdue shown distinctly, not assumed paid. Monthly contractual gross commitment separate from remaining cash need and actual outflow.

## 6. Acceptance case — synthetic quarterly group A

Two shares, base 10m/share (20m per round), calendar 3 months, round 2 payout 20/01/2027, expected net 140m with current-round payment covered (no separate cash payment), increment 3m each subsequent round after first payout, second payout amount/round/increment unknown, total group rounds not confirmed.
- 20/01/2027 round 2: projected +140m; projected separate outgoing 0; actual movement 0 until confirmation.
- 20/04/2027 round 3: projected -23m in expected-payout scenario. Actual-state amount remains 20m until first payout is recorded (unless separately confirmed terms effective in future); expose both clearly.
- 20/07/2027 round 4: same scenario conditional on no second payout.
- After actual first payout: actual cash +140m once; confirmed future gross 23m; remaining shares=1; current round no outstanding if full coverage confirmed.
- If second payout's incremental obligation is later confirmed as 2m, subsequent gross=25m (not automatically 26m). The second payout round itself still uses 23m unless a different agreement explicitly applies.
- End date and lifetime profit unknown. Do not assume 16 rounds or any unconfirmed input.
- If an account has corresponding manual plans, retain until linked migration, then supersede atomically, not double count.

## 7. Acceptance case — synthetic monthly-days group B

Base 1m/share, 100k increment after payout, already received and spent (historical payout not income, don't invent date/amount), schedule days 2/12/22 monthly if confirmed as fixed dates. Expected external payment per owned paid-out share 1.1m each round after payout. Unknown total rounds/start/actual payout amount remain unknown. Never merge with a separate borrowing from the same organizer.

## 8. Regression matrix / definition of done

| ID | Given / when | Expected |
|---|---|---|
| P01 | anchor round 2 on Jan 20, 3 months | round 3 Apr 20, not Jan 20 |
| P02 | 90 days vs 3 calendar months | distinct dates; explicit rule |
| P03 | monthly days 2/12/22 across Dec/Jan | Jan 2/12/22 exactly |
| P04 | Jan 31 monthly, leap/non-leap | Feb last day, March 31 |
| P05 | expected net 140m covers round 2 | expected inflow 140m, outflow 0; actual balance unchanged |
| P06 | payout net 140m with deduction 20m | actual +140m only; no extra 20m out; round settled |
| P07 | partial withholding and partial payment | only residual due; no double count |
| P08 | two shares before and after confirmed payout | 20m round 2, 23m round 3 |
| P09 | second payout different rate | sum actual increments, not a group-wide constant |
| P10 | same share payout repeated with new key | reject; actual balance unchanged |
| P11 | retry same key / conflicting payload | same result / conflict; no duplicate |
| P12 | partial contribution / overpayment | residual exact / explicit rejection or credit |
| P13 | no total rounds or historical amounts | draft/unknown end and profit; no fabricated records |
| P14 | date correction Jan → Apr | update source once; old plan superseded |
| P15 | plan confirmed actual | atomic transition; actual recorded once, forecast removed |
| P16 | cash plan imported into group | linked and superseded, calendar/MCP totals equal |
| P17 | late payment date differs from round date | correct round allocation; actual cash dated payment |
| P18 | concurrent writes / stale revision | one succeeds or merge with explicit conflict; no loss |
| P19 | frontend vs MCP vs API fixture | same dates, amounts, status, outstanding, actual net |
| P20 | last round paid vs not paid | close only when no unsettled obligations and shares resolved |
| P21 | opening cash and already-spent receipts | no invented opening cash or historical balance inflation |
| P22 | existing daily/weekly/monthly legacy records | no change to cash history; migration tested |
| P23 | actual correction / reversal | audit trail; recalculate dependent projections |
| P24 | missing increment / expected amount | unknown displayed, not guessed zero or fixed rate |
| P25 | canceled/paused plans | no false cash forecast; retain historical actuals |

## 9. Audit current implementation (observed code, not target)

- backend/cmd/server/phuong.go and src/phuong.ts: intervalDays/Months and actual payout increments exist, actual withholding reduces remaining amount. Independent Go/TS implementations risk drift; use shared contract and cross-language fixtures.
- backend/internal/finance/validate.go: requires total rounds and startDate, no incomplete draft; model has one planned payout pair per group, not per share.
- src/financeCalendar.ts and MCP upcoming payments: generated contribution and expected payout are independent; no planned withholding/net coverage, no source linkage for legacy cash plans; a net payout can be counted along with a separate outgoing forecast.
- monthlyPhuongCommitment is gross nominal commitment. It is used in budget reserve and must not be confused with actual/remaining external cash need.
- phuongTotals.netCash is interim actual cash, not final profit; incomplete historic records cannot establish final result.
- backend cash_balance.go correctly uses specialized actual net entries rather than forecast. Preserve this invariant.
- Current clamping of remaining due hides overpayment; multi-share actual payouts have basic duplicate validation but legacy single-share duplicates and plan lifecycle need audit.
- Fixed monthly dates [2,12,22], per-share expected terms, anchorRound, explicit exceptions, planned-to-actual linking, historical completeness, and end-to-end contract tests are outstanding.

## 10. Implementation order (gates)

P0: canonical backend calculation and input/output contract; draft support and migration; separate plans/actuals/net/gross; fix schedule anchor and rule; transactional idempotent event and projection linking; regression P01–P25.
P1: derive read APIs/MCP endpoints for forecast, actual, per-share state, next dates, obligations and uncertain totals; UI uses canonical outputs; shared fixtures and read-after-write.
P2: data migration dry-run with account-scoped IDs, user-confirmed history only; reconciliation report; synthetic staging integration, no real-account test writes; deployment/health/smoke and live schema verification. Do not mark complete while MCP schema stale or any blocking acceptance case fails. No changes to actual user records during BA.