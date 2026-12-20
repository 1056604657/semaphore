create table project__asset_snapshot (
    project_id int not null,
    inventory_id int not null,
    revision int not null,
    payload longtext not null,
    primary key (project_id, inventory_id),
    foreign key (inventory_id) references project__inventory(id) on delete cascade
);

create table project__asset_packages (
    project_id int not null,
    inventory_id int not null,
    asset_key varchar(64) not null,
    task_id int not null,
    payload longtext not null,
    primary key (project_id, inventory_id, asset_key),
    foreign key (inventory_id) references project__inventory(id) on delete cascade
);
