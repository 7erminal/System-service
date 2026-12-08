package main

import (
	"github.com/beego/beego/v2/client/orm/migration"
)

// DO NOT MODIFY
type Merchants_20261206_181017 struct {
	migration.Migration
}

// DO NOT MODIFY
func init() {
	m := &Merchants_20261206_181017{}
	m.Created = "20261206_181017"

	migration.Register("Merchants_20261206_181017", m)
}

// Run the migrations
func (m *Merchants_20261206_181017) Up() {
	// use m.SQL("CREATE TABLE ...") to make schema update
	m.SQL("CREATE TABLE merchants(`id` int(11) NOT NULL AUTO_INCREMENT,`merchant_name` varchar(80) NOT NULL,`merchant_code` varchar(80) NOT NULL,`merchant_reference_number` varchar(250) NOT NULL,`description` varchar(255) NOT NULL,`operator` varchar(255) NOT NULL,`date_created` datetime NOT NULL,`date_modified` datetime NOT NULL,`created_by` int(11) DEFAULT NULL,`modified_by` int(11) DEFAULT NULL,`active` int(11) DEFAULT NULL,PRIMARY KEY (`id`))")
}

// Reverse the migrations
func (m *Merchants_20261206_181017) Down() {
	// use m.SQL("DROP TABLE ...") to reverse schema update
	m.SQL("DROP TABLE `merchants`")
}
