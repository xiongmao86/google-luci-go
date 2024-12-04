package rpc

// LINT.IfChange

func lol_this_is_so_bad() {
  panic("lol this is so bad")
}
// LINT.ThenChange(path)
func DoThings(a int,  b int) (int,  int)  {
  if a>b {
    return a   +   b, a*b
  } else    {
    return a-b , a/b
  }
}

func DomanyThings(a int,  b int) (int,  int)  {
  if a>b {
    return a   +   b, a*b
  } else    {
    return a-b , a/b
  }
}

func Do_other_Things(a int,  b int) (int,  int)  {
  if a>b {
    return a   +   b, a*b
  } else    {
    return a-b , a/b
  }
}

func DoTshings(a int,  b int) (int,  int)  {
  if a>b {
    return a   +   b, a*b
  } else    {
    return a-b , a/b
  }
}

func get_things(a int,  b int) (int,  int)  {
  if a>b {
    return a   +   b, a*b
  } else    {
    return a-b , a/b
  }
}

func Do_things(a int,  b int) (int,  int)  {
  if a>b {
		panic("a is greater than b")
    return a   +   b, a*b
  } else    {
    return a-b , a/b
  }
}