package repository

// The nodes are accounts, and what accounts can share: phones and owners. To add one, copy what phones do.

// sharedNode is a type of node that two accounts can have in common, and the edge that leads to it.
type sharedNode struct {
	label, edge string
}

var (
	phoneNode = sharedNode{label: "Device", edge: "USED"}
	ownerNode = sharedNode{label: "Owner", edge: "HELD_BY"}
)

// path goes from one account to the others that share this node.
func (n sharedNode) path() string {
	return "MATCH (:Account {id: $id})-[:" + n.edge + "]->(:" + n.label + ")<-[:" + n.edge + "]-(b:Account)"
}

// add makes the account, the node and the edge, unless they are there.
func (n sharedNode) add() string {
	return "MERGE (a:Account {id: $account}) MERGE (n:" + n.label + " {id: $node}) MERGE (a)-[:" + n.edge + "]->(n)"
}

func (n sharedNode) forget() string {
	return "MATCH (:Account {id: $account})-[e:" + n.edge + "]->(:" + n.label + " {id: $node}) DELETE e"
}

// users are the accounts that have the node $id.
func (n sharedNode) users() string {
	return "MATCH (b:Account)-[:" + n.edge + "]->(:" + n.label + " {id: $id}) RETURN b.id"
}

// uses names each of this account's nodes once for every account that has it. The second MATCH finds this account too.
func (n sharedNode) uses() string {
	return "MATCH (:Account {id: $id})-[:" + n.edge + "]->(n:" + n.label + ") MATCH (n)<-[:" + n.edge + "]-(:Account) RETURN n.id"
}
