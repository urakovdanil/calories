-- The recommended БЖУ tile ("pfc") joins the key metrics. It goes after the
-- saved order, so a rearranged layout is kept as it is.
update preferences set metric_order = metric_order || '["pfc"]'::jsonb
where not metric_order ? 'pfc';
