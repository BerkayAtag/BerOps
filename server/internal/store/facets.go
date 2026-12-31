package store

import (
	"context"
	"strconv"
)

// FacetValue, bir filtre seçeneği ve o değeri taşıyan makine sayısıdır.
type FacetValue struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// MachineFacets, makine listesi filtre seçenekleridir.
type MachineFacets struct {
	Models        []FacetValue `json:"models"`
	OS            []FacetValue `json:"os"`
	Manufacturers []FacetValue `json:"manufacturers"`
	Tags          []FacetValue `json:"tags"`
}

// maxFacetValues, her seçenek listesinin üst sınırıdır (en sık görülenler kalır).
const maxFacetValues = 500

// GetMachineFacets, OU kapsamındaki makinelerin filtre seçeneklerini sayılarıyla döner.
func (s *Store) GetMachineFacets(ctx context.Context, scope []string) (*MachineFacets, error) {
	var args []any
	cond := scopeCond("m.ad_ou", scope, func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	})
	if cond == "" {
		cond = "true"
	}
	// Etiketler, etiket filtresiyle aynı büyük/küçük harf kuralıyla gruplanır.
	tagGroup := `lower(translate(t.tag, 'İı', 'ii') COLLATE "und-x-icu")`
	var out MachineFacets
	for _, q := range []struct {
		dst             *[]FacetValue
		value, from, by string
	}{
		{&out.Models, "m.model", "machines m", "lower(m.model)"},
		{&out.OS, "m.os_name", "machines m", "lower(m.os_name)"},
		{&out.Manufacturers, "m.manufacturer", "machines m", "lower(m.manufacturer)"},
		{&out.Tags, "t.tag", "machine_tags t JOIN machines m ON m.id = t.machine_id", tagGroup},
	} {
		rows, err := s.pool.Query(ctx, `SELECT min(`+q.value+`), count(DISTINCT m.id) FROM `+q.from+
			` WHERE `+q.value+` <> '' AND `+cond+` GROUP BY `+q.by+
			` ORDER BY 2 DESC, 1 LIMIT `+strconv.Itoa(maxFacetValues), args...)
		if err != nil {
			return nil, err
		}
		list := []FacetValue{}
		for rows.Next() {
			var v FacetValue
			if err := rows.Scan(&v.Value, &v.Count); err != nil {
				rows.Close()
				return nil, err
			}
			list = append(list, v)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		*q.dst = list
	}
	return &out, nil
}
