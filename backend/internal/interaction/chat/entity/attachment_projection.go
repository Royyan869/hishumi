package entity

// SanitizeForSaleReferenceAttachment removes persisted preview data from a
// historical Chat For Sale reference. The reference is identity only; current
// display data must come from the viewer-authorized resource projection.
func SanitizeForSaleReferenceAttachment(attachment map[string]interface{}) map[string]interface{} {
	if attachment == nil {
		return nil
	}
	attachmentType, _ := attachment["type"].(string)
	data, _ := attachment["data"].(map[string]interface{})
	if data == nil {
		return attachment
	}
	var targetType string
	var targetID interface{}
	switch attachmentType {
	case "reference":
		targetType, _ = data["target_type"].(string)
		if targetType != "for_sale" {
			return attachment
		}
		targetID = data["target_id"]
	case "for_sale":
		targetType = "for_sale"
		targetID = data["for_sale_id"]
	default:
		return attachment
	}

	identity := map[string]interface{}{"target_type": targetType}
	if targetID != nil {
		identity["target_id"] = targetID
	}
	return map[string]interface{}{
		"type": "reference",
		"data": identity,
	}
}
