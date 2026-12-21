create table project__cloud_state (
    project_id int not null,
    kind varchar(12) not null,
    revision int not null,
    payload longtext not null,
    primary key (project_id, kind),
    foreign key (project_id) references project(id) on delete cascade
);

create table project__cloud_packages (
    project_id int not null,
    asset_key varchar(64) not null,
    task_id int not null,
    payload longtext not null,
    primary key (project_id, asset_key),
    foreign key (project_id) references project(id) on delete cascade
);
