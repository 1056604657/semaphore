alter table `access_key` add `custodian` varchar(80) null;
alter table `access_key` add `purpose` varchar(200) null;
alter table `access_key` add `rotate_on` varchar(10) null;
