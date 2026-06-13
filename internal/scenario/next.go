package scenario

// Planned scenarios. These are intentionally not registered yet: each needs a
// target endpoint contract and an invariant the oracle can observe, and I'd
// rather ship one that works than three that pretend to.
//
//   double-spend         one balance, two concurrent debits; invariant is
//                        balance never goes below zero and debits sum to the
//                        amount actually withdrawn.
//   coupon-double-redeem single-use coupon redeemed by N concurrent carts;
//                        invariant is redemptions <= 1.
//   reservation-leak     hold/confirm/release flow under churn; invariant is
//                        reserved + available == capacity once settled (no
//                        units stuck in a phantom hold).
//
// Wiring one up is: implement Scenario (Request + Invariants) and call
// register() in an init, same shape as checkoutLastItem.
