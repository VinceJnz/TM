package migrations

// Retired migrations remain valid in existing ledgers. Fresh installs never run them.
var retiredMigrationChecksums = map[string]string{
	"0043_parallel_trip_attendance.sql":           "22385e2138c8df054487510cd6b2add95418d2052a65d44cec39785aedc513fc",
	"0044_parallel_trip_dates.sql":                "a82a1e68912c1dff8c2f6c04ca81ff223b82295968699d8cf3fd6134476c7374",
	"0045_parallel_trip_bookers.sql":              "dc52b91b6ae8b67d8cd26f6b01a31e5dfc15728a52587b092d42ff32122b6d97",
	"0046_parallel_inventory.sql":                 "676e831416f57f52e87a3a24e6a36af358d29ec60f84611990738937e6204de4",
	"0047_parallel_inventory_prices.sql":          "3bf9f41fab4a7205b892f4c7289c59588f62344a149cad9656f3ec739ac45516",
	"0048_parallel_inventory_reservations.sql":    "bf7e760cb1b13532509ce64dad899ee97d521fb3f9ec5ccf7be12efd115f5dcf",
	"0049_parallel_reservation_payments.sql":      "478e8e42e2bd995db37c4498e5c178ff8c4b44ff3b20946f778b59187a2e8eb1",
	"0050_parallel_inventory_vouchers.sql":        "0db1b532c04fcaae57baa8c04e8be9d33aff3a51cce1e024d023ea555d42ea12",
	"0051_parallel_reservation_refunds.sql":       "88335a017e54d0e79b314f119b726f814358524bd1b0793e0b1a1f7c78c79c72",
	"0052_parallel_inventory_eligibility.sql":     "ec8067a6b1d6a3350cd3e48043f3bbdc922cfbaee44a0e23bf9195b1769ecd8f",
	"0053_parallel_release_lodge_allocations.sql": "c00252085e914463587f484ea2332e3d80dd969cd1a8b9a8b3d9821a88342d47",
	"0054_parallel_membership_orders.sql":         "03fed9a4055be81df94745e4f3eb8e5ceffd7340df4923fadb087494ef576aaf",
	"0055_parallel_trip_entry_orders.sql":         "09a8bd8e8a354174055ff404491e47d0291ce1b4c58b2a52ec80c33d2121c09a",
	"0056_parallel_trip_leader_approval.sql":      "80ec65e89045a61e5b0537c27b49f10d9fdb65aa1c2c9c4fef02545d99f4bcfb",
	"0057_booking_catalogue_and_trip_rates.sql":   "9252d5c3b2f7bbaf54354d900235d682fe7e2c7600a586215c83c5e93b120475",
	"0058_parallel_trip_publication.sql":          "0fcac0c07e9c96d15f4f42b84f904598cd5ce23c2da6f49963a74019579b2666",
	"0059_inventory_variant_management.sql":       "e15785328e3d53925a6e1412beee88813f3a7688fc76ff84923dbb538274e7c7",
	"0060_trip_inventory.sql":                     "cba5e3d3d4114cb68a8d415a9c595cae95afd59a2fd5c4dc8391c88116304f09",
	"0061_trip_inventory_items.sql":               "b73f17e3776981ae4e30ac884fa180987026633714e1b5c223919db8ea1ec806",
}
