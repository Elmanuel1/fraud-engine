"""The graph database: accounts, phones and owners, joined by who used what, who owns what and who passed money on.

Every phone, owner and quick payment is added the moment it happens, and every question is asked live.
All database code lives here. The queries are Cypher, so another Cypher database can replace this one.
"""
from collections import Counter, defaultdict, deque

import ladybug

from .rulebook import within

SCHEMA = """
CREATE NODE TABLE Account(id STRING PRIMARY KEY);
CREATE NODE TABLE Device(id STRING PRIMARY KEY);
CREATE NODE TABLE Owner(id STRING PRIMARY KEY);
CREATE REL TABLE HELD_BY(FROM Account TO Owner);
CREATE REL TABLE USED(FROM Account TO Device);
CREATE REL TABLE PASSED_TO(FROM Account TO Account);
"""

NEIGHBOURS = {
    "phone": "MATCH (:Account {id: $id})-[:USED]->(:Device)<-[:USED]-(b:Account)",
    "owner": "MATCH (:Account {id: $id})-[:HELD_BY]->(:Owner)<-[:HELD_BY]-(b:Account)",
    "money_from": "MATCH (:Account {id: $id})<-[:PASSED_TO]-(b:Account)",
    "money_to": "MATCH (:Account {id: $id})-[:PASSED_TO]->(b:Account)",
    "destination": "MATCH (:Account {id: $id})-[:PASSED_TO]->(x:Account)<-[:PASSED_TO]-(b:Account) WHERE x.id <> 'CASH'",
}

KINDS = {"phone": "phone", "owner": "same owner", "money_from": "fast money", "money_to": "fast money", "destination": "same destination"}


class Graph:
    def __init__(self, settings, path=":memory:"):
        self._limits, self._passing_on = settings.graph, settings.passing_on
        self._smallest_pass = settings.passing_on.least_amount * settings.country.small_units
        self._db = ladybug.Database(path, max_num_threads=1)
        self._connection = ladybug.Connection(self._db)
        self._accounts, self._users, self._linked = set(), defaultdict(set), set()
        self._phones = defaultdict(set)
        self._owner, self._held = {}, defaultdict(set)
        latest = settings.graph.recent_payments
        self._recent = defaultdict(lambda: deque(maxlen=latest))
        self.reports = Counter()
        self.listed = set()
        for statement in SCHEMA.split(";"):
            if statement.strip():
                self._run(statement)

    def _run(self, query, **parameters):
        result = self._connection.execute(query, parameters)
        return result.get_all() if result.get_num_tuples() else []

    def _add_account(self, account):
        if account not in self._accounts:
            self._accounts.add(account)
            self._run("MERGE (:Account {id: $id})", id=account)

    def add_device_use(self, account, device):
        users = self._users[device]
        if account in users:
            return
        users.add(account)
        self._phones[account].add(device)
        if len(users) > 1:
            self._linked |= users
        self._add_account(account)
        self._run("MERGE (:Device {id: $id})", id=device)
        self._run("MATCH (a:Account {id: $account}), (d:Device {id: $device}) MERGE (a)-[:USED]->(d)",
                  account=account, device=device)

    def add_owner(self, account, owner):
        """The owner is the person's BVN, so one person's accounts are linked from the day they open."""
        held = self._held[owner]
        held.add(account)
        self._owner[account] = owner
        if len(held) > 1:
            self._linked |= held
        self._add_account(account)
        self._run("MERGE (:Owner {id: $id})", id=owner)
        self._run("MATCH (a:Account {id: $account}), (o:Owner {id: $owner}) MERGE (a)-[:HELD_BY]->(o)",
                  account=account, owner=owner)

    def accounts_held(self, account):
        return len(self._held.get(self._owner.get(account), ()))

    def add_payment(self, at, source, dest, amount):
        rule = self._passing_on
        passed = amount >= self._smallest_pass and any(
            not sent and within(when, at, rule.within_hours) and amount <= size and amount * 100 >= size * rule.least_percent
            for when, size, sent, _ in self._recent[source])
        self._recent[source].append((at, amount, True, passed))
        self._recent[dest].append((at, amount, False, False))
        if passed:
            self._linked |= {source, dest}
            self._add_account(source)
            self._add_account(dest)
            self._run("MATCH (a:Account {id: $source}), (b:Account {id: $dest}) MERGE (a)-[:PASSED_TO]->(b)",
                      source=source, dest=dest)

    def add_report(self, account):
        """This account received a payment that somebody has reported as fraud."""
        self.reports[account] += 1

    def add_listed(self, account):
        """The owner is on the national fraud watchlist, so the account counts as reported everywhere in the graph."""
        if account not in self.listed:
            self.listed.add(account)
            self.reports[account] += 1

    def _passing(self, account):
        """(payments passed on, share of incoming), from its latest payments, so an old account that turns bad shows."""
        recent = self._recent.get(account, ())
        passes = sum(passed for _, _, _, passed in recent)
        return passes, passes / max(1, sum(not sent for _, _, sent, _ in recent))

    def moves_money_fast(self, account, least=None):
        passes, share = self._passing(account)
        return passes >= (least or self._passing_on.suspicious_payments) and share >= self._passing_on.share_percent / 100

    def _suspicion(self, account):
        return self.reports.get(account, 0), self.moves_money_fast(account), self._passing(account)

    def neighbours(self, account):
        """{link: accounts}: the most suspicious of each kind, so harmless links cannot hide a bad one."""
        if account not in self._linked:  # shares no phone and passed no money, so there is nothing to find
            return {link: [] for link in NEIGHBOURS}
        found = {}
        for link, match in NEIGHBOURS.items():
            others = sorted({b for b, in self._run(match + " RETURN DISTINCT b.id", id=account)} - {account, "CASH"})
            found[link] = sorted(others, key=self._suspicion, reverse=True)[:self._limits.links_of_each_kind]
        return found

    def links(self, account):
        """Everything the rules need to know about one account, right now."""
        near = self.neighbours(account)
        reported = {link: sum(b in self.reports for b in others) for link, others in near.items()}
        listed = account in self.listed
        return {"reports": self.reports.get(account, 0) - listed, "watchlisted": listed,
                "moves_money_fast": self.moves_money_fast(account, self._passing_on.scoring_payments) and self._passing_on.within_hours,
                "phone_with_reported": reported["phone"], "owner_with_reported": reported["owner"],
                "money_from_reported": reported["money_from"],
                "destination_with_reported": reported["destination"], "ring": self.ring(account, near)}

    def ring(self, account, near=None):
        """The other suspicious accounts reachable by shared phones and fast money, going only through each other.

        Returns (accounts, kinds of link that tie them together).
        """
        members, kinds, waiting = set(), set(), [near or self.neighbours(account)]
        while waiting and len(members) < self._limits.largest_ring:
            for link, others in waiting.pop().items():
                for other in others:
                    if other != account and (other in self.reports or self.moves_money_fast(other)):
                        kinds.add(KINDS[link])
                        if other not in members:
                            members.add(other)
                            waiting.append(self.neighbours(other))
        return members, kinds

    def clear_victim(self, account, paid_to, stolen_with=None):
        """A victim is not part of the ring: forget the payment to the fraudster, and the fraudster's phone."""
        self._run("MATCH (:Account {id: $a})-[p:PASSED_TO]->(:Account {id: $b}) DELETE p", a=account, b=paid_to)
        if stolen_with and account in self._users.get(stolen_with, ()):
            self._users[stolen_with].discard(account)
            self._phones[account].discard(stolen_with)
            self._run("MATCH (:Account {id: $a})-[u:USED]->(:Device {id: $d}) DELETE u", a=account, d=stolen_with)

    def shares_phone(self, account):
        return any(len(self._users[device]) > 1 for device in self._phones.get(account, ()))

    def reported_users(self, device, besides):
        """Reported accounts that have used this phone, other than the one paying now."""
        return sorted(a for a in self._users.get(device, ()) if a != besides and a in self.reports)
