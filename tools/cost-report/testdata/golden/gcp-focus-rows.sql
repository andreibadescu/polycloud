SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', ChargePeriodStart) AS period_start,
  FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', ChargePeriodEnd) AS period_end, BillingCurrency AS currency,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(x_Labels) AS l WHERE l.key = 'session') AS session,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(x_Labels) AS l WHERE l.key = 'site') AS site,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(x_Labels) AS l WHERE l.key = 'tenant') AS tenant,
  CAST(SUM(BilledCost) AS STRING) AS net,
  CAST(SUM((SELECT IFNULL(SUM(c.Amount), 0) FROM UNNEST(x_Credits) AS c)) AS STRING) AS credits
FROM `polycloud-persist-fx01.gcp_billing_immutable_01A2B3_C4D5E6_F7A8B9_us.gcp_billing_export_focus_01A2B3_C4D5E6_F7A8B9`
WHERE ChargePeriodEnd > PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_start)
  AND ChargePeriodStart < PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_end)
GROUP BY period_start, period_end, currency, session, site, tenant
