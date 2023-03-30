luci.project(name = "foo")

def test_duplicate_names():
    conds = [cq.post_action_triggering_condition(
        mode = cq.MODE_DRY_RUN,
        statuses = [cq.STATUS_SUCCEEDED],
    )]
    action = lambda name: cq.post_action_gerrit_label_votes(
        name = name,
        labels = {"foo": 1},
        conditions = conds,
    )

    assert.fails(
        lambda: luci.cq_group(
            name = "main",
            watch = cq.refset("https://example.googlesource.com/repo1"),
            acls = [acl.entry(acl.CQ_COMMITTER, groups = ["committer"])],
            post_actions = [action("name-1"), action("name-1")],
        ),
        "duplicate post_action name 'name-1'",
    )
    luci.cq_group(
        name = "main",
        watch = cq.refset("https://example.googlesource.com/repo1"),
        acls = [acl.entry(acl.CQ_COMMITTER, groups = ["committer"])],
        post_actions = [action("name-1"), action("name-2")],
    )

test_duplicate_names()
