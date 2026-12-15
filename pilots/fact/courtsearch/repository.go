// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The projections and aliases mirror Hibernate's observed query shape.
const (
	courtColumns  = `c1_0."id",c1_0."alert",c1_0."alert_cy",c1_0."cci_code",c1_0."court_code",c1_0."directions",c1_0."directions_cy",c1_0."displayed",c1_0."gbs",c1_0."hide_aols",c1_0."image_file",c1_0."info",c1_0."info_cy",c1_0."lat",c1_0."location_code",c1_0."lon",c1_0."magistrate_code",c1_0."name",c1_0."name_cy",c1_0."number",c1_0."region_id",c1_0."slug",c1_0."updated_at",c1_0."welsh_enabled"`
	findCourtsSQL = `select ` + courtColumns + ` from "search_court" c1_0
where upper(c1_0."name") like upper($1) escape '\' and c1_0."displayed"=$2 order by c1_0."name"`
	findInPersonSQL = `select ip1_0."id",ip1_0."access_scheme",ip1_0."common_platform",ci1_0."id",ci1_0."alert",ci1_0."alert_cy",ci1_0."cci_code",ci1_0."court_code",ci1_0."directions",ci1_0."directions_cy",ci1_0."displayed",ci1_0."gbs",ci1_0."hide_aols",ci1_0."image_file",ci1_0."info",ci1_0."info_cy",ci1_0."lat",ci1_0."location_code",ci1_0."lon",ci1_0."magistrate_code",ci1_0."name",ci1_0."name_cy",ci1_0."number",ci1_0."region_id",sc1_0."id",sc1_0."intro_paragraph",sc1_0."intro_paragraph_cy",ci1_0."slug",ci1_0."updated_at",ci1_0."welsh_enabled",ip1_0."is_in_person"
from "search_inperson" ip1_0 left join "search_court" ci1_0 on ci1_0."id"=ip1_0."court_id"
left join "search_servicecentre" sc1_0 on ci1_0."id"=sc1_0."court_id"
where ip1_0."court_id"=$1`
	findServiceCentreSQL = `select sc1_0."id",ci1_0."id",ci1_0."alert",ci1_0."alert_cy",ci1_0."cci_code",ci1_0."court_code",ci1_0."directions",ci1_0."directions_cy",ci1_0."displayed",ci1_0."gbs",ci1_0."hide_aols",ci1_0."image_file",ip1_0."id",ip1_0."access_scheme",ip1_0."common_platform",ip1_0."is_in_person",ci1_0."info",ci1_0."info_cy",ci1_0."lat",ci1_0."location_code",ci1_0."lon",ci1_0."magistrate_code",ci1_0."name",ci1_0."name_cy",ci1_0."number",ci1_0."region_id",ci1_0."slug",ci1_0."updated_at",ci1_0."welsh_enabled",sc1_0."intro_paragraph",sc1_0."intro_paragraph_cy"
from "search_servicecentre" sc1_0 left join "search_court" ci1_0 on ci1_0."id"=sc1_0."court_id"
left join "search_inperson" ip1_0 on ci1_0."id"=ip1_0."court_id"
where sc1_0."court_id"=$1`
)

type court struct {
	ID           int32
	Alert        *string
	AlertCy      *string
	CCICode      *int32
	CourtCode    *int32
	Directions   *string
	DirectionsCy *string
	Displayed    bool
	GBS          *string
	HideAols     *bool
	ImageFile    *string
	Info         *string
	InfoCy       *string
	Lat          *float64
	LocationCode *int32
	Lon          *float64
	Magistrate   *int32
	Name         *string
	NameCy       *string
	Number       *int32
	RegionID     *int32
	Slug         *string
	UpdatedAt    *time.Time
	WelshEnabled *bool
	InPerson     *inPerson      `db:"-"`
	Service      *serviceCentre `db:"-"`
}

type inPerson struct {
	ID             *int32
	AccessScheme   *bool
	CommonPlatform *bool
	IsInPerson     *bool
}

type serviceCentre struct {
	ID               *int32
	IntroParagraph   *string
	IntroParagraphCy *string
}

var prefixEscape = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`)

func findCourtByNameStartingWithIgnoreCaseAndDisplayedOrderByNameAsc(ctx context.Context, db *pgx.Conn, prefix string, displayed bool) ([]court, error) {
	rows, err := db.Query(ctx, findCourtsSQL, prefixEscape.Replace(prefix)+"%", displayed)
	if err != nil {
		return nil, fmt.Errorf("find courts by prefix: %w", err)
	}
	courts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[court])
	if err != nil {
		return nil, fmt.Errorf("hydrate courts: %w", err)
	}
	for i := range courts {
		if err := courts[i].loadAssociations(ctx, db); err != nil {
			return nil, err
		}
	}
	return courts, nil
}

func (c *court) loadAssociations(ctx context.Context, db *pgx.Conn) error {
	var inPerson inPerson
	var centre serviceCentre

	// Hibernate loads the inverse InPerson association first. Its join
	// can initialise a present ServiceCentre. A null join leaves the
	// inverse ServiceCentre lookup to do. The repeated court columns
	// describe the court already in memory.
	err := db.QueryRow(ctx, findInPersonSQL, c.ID).Scan(
		&inPerson.ID, &inPerson.AccessScheme, &inPerson.CommonPlatform,
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		&centre.ID, &centre.IntroParagraph, &centre.IntroParagraphCy, nil, nil, nil,
		&inPerson.IsInPerson,
	)
	if err == nil {
		c.InPerson = &inPerson
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("load InPerson for court %d: %w", c.ID, err)
	}
	if centre.ID == nil {
		err = db.QueryRow(ctx, findServiceCentreSQL, c.ID).Scan(
			&centre.ID,
			nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
			nil, nil, nil, nil, nil, nil, nil, &centre.IntroParagraph, &centre.IntroParagraphCy,
		)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("load ServiceCentre for court %d: %w", c.ID, err)
		}
	}
	if centre.ID != nil {
		c.Service = &centre
	}
	return nil
}
