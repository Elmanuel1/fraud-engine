package repository

import (
	"context"
	"slices"

	"fraudengine/internal/model"
)

// GraphDatabase is any graph database that understands Cypher.
type GraphDatabase interface {
	// Run changes the graph.
	Run(ctx context.Context, query string, with map[string]any) error
	// IDs returns the first column of every row.
	IDs(ctx context.Context, query string, with map[string]any) ([]string, error)
}

// GraphRepository joins accounts by what they share and by money that was passed on quickly. Accounts, phones and
// owners are its nodes. Using a phone, being held by an owner and passing money on are its edges.
type GraphRepository struct {
	db GraphDatabase
}

type values = map[string]any

const (
	cash       = "CASH"
	addPass    = "MERGE (a:Account {id: $source}) MERGE (b:Account {id: $dest}) MERGE (a)-[:PASSED_TO]->(b)"
	forgetPass = "MATCH (:Account {id: $a})-[p:PASSED_TO]->(:Account {id: $b}) DELETE p"
)

// The paths go from the account $id to every account b.
var paths = [model.AllConnections]string{
	model.SamePhone:       phoneNode.path(),
	model.SameOwner:       ownerNode.path(),
	model.GotMoneyFrom:    "MATCH (:Account {id: $id})<-[:PASSED_TO]-(b:Account)",
	model.SentMoneyTo:     "MATCH (:Account {id: $id})-[:PASSED_TO]->(b:Account)",
	model.SameDestination: "MATCH (:Account {id: $id})-[:PASSED_TO]->(x:Account)<-[:PASSED_TO]-(b:Account) WHERE x.id <> 'CASH'",
}

// Neighbours are the accounts tied to this one over one edge or two.
func (r *GraphRepository) Neighbours(ctx context.Context, account string) (found model.Neighbours, err error) {
	for i, path := range paths {
		others, err := r.db.IDs(ctx, path+" RETURN DISTINCT b.id", values{"id": account})
		if err != nil {
			return found, err
		}
		found[i] = slices.DeleteFunc(others, func(id string) bool { return id == account || id == cash })
	}
	return found, nil
}

// AddPass says that one account passed money on to another. The same twice counts once.
func (r *GraphRepository) AddPass(ctx context.Context, from, to string) error {
	return r.db.Run(ctx, addPass, values{"source": from, "dest": to})
}

func (r *GraphRepository) ForgetPass(ctx context.Context, from, to string) error {
	return r.db.Run(ctx, forgetPass, values{"a": from, "b": to})
}

func (r *GraphRepository) AddPhone(ctx context.Context, account, device string) error {
	return r.db.Run(ctx, phoneNode.add(), values{"account": account, "node": device})
}

func (r *GraphRepository) ForgetPhone(ctx context.Context, account, device string) error {
	return r.db.Run(ctx, phoneNode.forget(), values{"account": account, "node": device})
}

// PhoneUsers are the accounts that used this phone.
func (r *GraphRepository) PhoneUsers(ctx context.Context, device string) ([]string, error) {
	return r.db.IDs(ctx, phoneNode.users(), values{"id": device})
}

// SharesPhone says whether another account used a phone of this one.
func (r *GraphRepository) SharesPhone(ctx context.Context, account string) (bool, error) {
	accounts, err := r.most(ctx, phoneNode, account)
	return accounts > 1, err
}

// AddOwner connects one person's accounts. The owner is the person's BVN.
func (r *GraphRepository) AddOwner(ctx context.Context, account, owner string) error {
	return r.db.Run(ctx, ownerNode.add(), values{"account": account, "node": owner})
}

// AccountsHeld counts the accounts of this account's owner.
func (r *GraphRepository) AccountsHeld(ctx context.Context, account string) (int, error) {
	return r.most(ctx, ownerNode, account)
}

// most is the largest number of accounts on any one of this account's nodes, itself included.
func (r *GraphRepository) most(ctx context.Context, n sharedNode, account string) (largest int, err error) {
	nodes, err := r.db.IDs(ctx, n.uses(), values{"id": account})
	accounts := map[string]int{}
	for _, node := range nodes {
		accounts[node]++
		largest = max(largest, accounts[node])
	}
	return largest, err
}
