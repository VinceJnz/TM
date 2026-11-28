DELETE FROM st_group_resource AS grant_row
USING et_resource AS resource
WHERE grant_row.resource_id = resource.id
  AND lower(resource.name) = 'groupbooking';

DELETE FROM et_resource WHERE lower(name) = 'groupbooking';

ALTER TABLE at_bookings DROP COLUMN group_booking_id;
DROP TABLE at_group_bookings;
