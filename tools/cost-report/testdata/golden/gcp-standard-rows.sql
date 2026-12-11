SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', usage_start_time) AS period_start,
  FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', usage_end_time) AS period_end, currency AS currency,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(labels) AS l WHERE l.key = 'session') AS session,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(labels) AS l WHERE l.key = 'site') AS site,
  (SELECT STRING_AGG(l.value, ',') FROM UNNEST(labels) AS l WHERE l.key = 'tenant') AS tenant,
  CAST(SUM(CAST(cost AS NUMERIC)) AS STRING) AS gross,
  CAST(SUM((SELECT IFNULL(SUM(CAST(c.amount AS NUMERIC)), 0) FROM UNNEST(credits) AS c)) AS STRING) AS credits
FROM `polycloud-persist-fx01.pc_gcp0_billing_fixture.gcp_billing_export_v1_01A2B3_C4D5E6_F7A8B9`
WHERE usage_end_time > PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_start)
  AND usage_start_time < PARSE_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', @read_end)
GROUP BY period_start, period_end, currency, session, site, tenant
