luci.project(name = "foo")

def cq_group(name, post_actions):
    luci.cq_group(
        name = name,
        watch = cq.refset("https://example.googlesource.com/repo1"),
        acls = [acl.entry(acl.CQ_COMMITTER, groups = ["committer"])],
        post_actions = post_actions,
    )

def test_duplicate_names():
    action = lambda name: cq.post_action_gerrit_label_votes(
        name = name,
        labels = {"foo": 1},
        conditions = [cq.post_action_triggering_condition(
            cq.MODE_DRY_RUN,
            [cq.STATUS_SUCCEEDED],
        )],
    )
    assert.fails(
        lambda: cq_group("main", [action("name-1"), action("name-1")]),
        "duplicate post_action name 'name-1'",
    )
    cq_group("main", [action("name-1"), action("name-2")])

def test_multiple_votes():
    # Same label, different values, but no overlapped conditions.
    cond = cq.post_action_triggering_condition
    cq_group("multiple_votes_ok1", [
        cq.post_action_gerrit_label_votes(
            name = "act1",
            labels = {"foo": 1},
            conditions = [cond(cq.MODE_DRY_RUN, [cq.STATUS_SUCCEEDED])],
        ),
        cq.post_action_gerrit_label_votes(
            name = "act2",
            labels = {"foo": 2},
            conditions = [cond(cq.MODE_FULL_RUN, [cq.STATUS_SUCCEEDED])],
        ),
    ])

    # Same label, same value, same condition.
    cq_group("multiple_votes_ok2", [
        cq.post_action_gerrit_label_votes(
            name = "act1",
            labels = {"foo": 1},
            conditions = [cond(cq.MODE_DRY_RUN, [cq.STATUS_SUCCEEDED])],
        ),
        cq.post_action_gerrit_label_votes(
            name = "act2",
            labels = {"foo": 1},
            conditions = [cond(cq.MODE_DRY_RUN, [cq.STATUS_SUCCEEDED])],
        ),
    ])

    # Same label, different values, and overlapped conditions.
    assert.fails(lambda: cq_group("multiple_votes_err_1", [
        cq.post_action_gerrit_label_votes(
            name = "act1",
            labels = {"foo": 1},
            conditions = [cond(cq.MODE_DRY_RUN, [cq.STATUS_SUCCEEDED])],
        ),
        cq.post_action_gerrit_label_votes(
            name = "act2",
            labels = {"foo": 2},
            conditions = [
                cond(cq.MODE_DRY_RUN, [cq.STATUS_FAILED, cq.STATUS_SUCCEEDED]),
            ],
        ),
    ]), "post_action 'act1' already configured a vote for label 'foo' with value 1")

test_duplicate_names()
test_multiple_votes()
